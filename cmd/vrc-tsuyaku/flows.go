package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync/atomic"

	"github.com/motoki317/vrc-tsuyaku/internal/audio"
	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
	"github.com/motoki317/vrc-tsuyaku/internal/glossary"
	"github.com/motoki317/vrc-tsuyaku/internal/pipeline"
)

type flowStatus string

const (
	flowStopped  flowStatus = "stopped"
	flowStarting flowStatus = "starting"
	flowRunning  flowStatus = "running"
	flowFailed   flowStatus = "error"
)

type flowState struct {
	State flowStatus   `json:"state"`
	Error string       `json:"error,omitempty"`
	Code  errcode.Code `json:"code,omitempty"`
}

func flowError(err error) flowState {
	return flowState{State: flowFailed, Error: withDataDirHint(err).Error(), Code: errcode.Of(err)}
}

func (s flowState) active() bool {
	return s.State == flowStarting || s.State == flowRunning
}

func (s flowState) waitingForModel() bool {
	return s.Code == errcode.MissingDownloads || s.Code == errcode.LicenseRequired
}

type flowRun struct {
	partials *pipeline.Partials
	cancel   context.CancelFunc
	done     chan struct{}
	status   flowState
	// Use NaN for a missing dBFS reading because zero is a valid level.
	level atomic.Uint64
}

func (r *flowRun) clearLevel() { r.level.Store(math.Float64bits(math.NaN())) }

// At 1.5 dB per 32 ms window, a sound between two of the page's 100 ms polls
// reads at most about 5 dB low.
const levelFallDB = 1.5

func (r *flowRun) meter(level float64) {
	if previous := math.Float64frombits(r.level.Load()); !math.IsNaN(previous) {
		level = max(level, previous-levelFallDB)
	}
	r.level.Store(math.Float64bits(level))
}

func flowSource(name config.Flow, microphoneID string) audio.Source {
	if name == config.World {
		// Wine can use the product name for the stream. No test covers VRChat under Proton, so treat that name as an assumption.
		return audio.Application("VRChat.exe", "VRChat")
	}
	return audio.Microphone(microphoneID)
}

func (a *app) startEnabled() {
	a.operations.Lock()
	defer a.operations.Unlock()
	a.mu.Lock()
	s := a.settings
	valid := a.settingsError == "" && a.instance.State != instanceWaiting
	a.mu.Unlock()
	if !valid {
		return
	}
	for _, name := range config.FlowNames() {
		if s.Flows.Enabled(name) {
			_ = a.start(name, s)
		}
	}
}

// Model initialization runs outside operations so stop can cancel a pending start.
func (a *app) start(name config.Flow, s config.Settings) error {
	a.mu.Lock()
	if a.flows[name].status.active() {
		a.mu.Unlock()
		return nil
	}
	if err := a.checkStart(name, s); err != nil {
		a.mu.Unlock()
		a.refuseStart(name, err)
		return err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	run := &flowRun{partials: a.flows[name].partials, cancel: cancel, done: make(chan struct{}), status: flowState{State: flowStarting}}
	run.clearLevel()
	run.partials.Configure(s.Flows.Streaming(name))
	a.flows[name] = run
	a.mu.Unlock()
	a.emit(name, kindState, string(flowStarting))
	go func() {
		defer close(run.done)
		defer cancel()
		stages, err := a.prepare(ctx, name, needsOf(name, s))
		if err == nil && ctx.Err() == nil {
			stages.Settings = func() pipeline.PhraseSettings {
				a.mu.Lock()
				defer a.mu.Unlock()
				source, target := a.settings.Flows.Languages(name)
				box := a.settings.Chatbox
				format := box.Template
				if name == config.World {
					format = chatbox.DefaultTemplate
				}
				terms := glossary.Terms(a.settings.Glossary, source, target)
				return pipeline.PhraseSettings{
					SourceLang: source, TargetLang: target, Template: format,
					ReadingTime: chatbox.NewReadingTime(box.ReadingBase, box.ReadingFactor),
					Terms:       terms,
				}
			}
			stages.CutLevel = func() float64 {
				a.mu.Lock()
				defer a.mu.Unlock()
				return a.settings.Flows.CutLevel(name)
			}
			stages.Meter = run.meter
			stages.Partials = run.partials
			stages.Priority = &a.priority
			if name == config.Self {
				stages.Chatbox = &a.chatbox
			}
			a.mu.Lock()
			run.status = flowState{State: flowRunning}
			a.mu.Unlock()
			a.emit(name, kindState, string(flowRunning))
			stages.Emit = func(e pipeline.Event) { a.events.publish(name, e) }
			err = a.models.run(ctx, stages)
			run.clearLevel()
		}
		if stages.Close != nil {
			stages.Close()
		}
		a.mu.Lock()
		run.status = flowState{State: flowStopped}
		if err != nil && ctx.Err() == nil {
			run.status = flowError(err)
		}
		state := run.status
		if ctx.Err() == nil {
			if state.Error != "" {
				a.events.publish(name, pipeline.Event{Kind: pipeline.KindError, Code: state.Code, Text: state.Error})
			} else {
				a.emit(name, kindState, string(state.State))
			}
		}
		a.mu.Unlock()
	}()
	return nil
}

// The caller must hold mu while checking artifact state.
func (a *app) checkStart(name config.Flow, s config.Settings) error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	if a.instance.State == instanceWaiting {
		return errInstancePending
	}
	var missing []string
	spoken, _ := s.Flows.Languages(name)
	required, err := catalog.Required(spoken, s.Translator)
	if err != nil {
		return err
	}
	for _, id := range required {
		state := a.artifacts[id]
		if state.State != artifactInstalled {
			missing = append(missing, state.Artifact.Name)
		} else if key := state.Artifact.AcceptanceKey; key != "" && s.LicensesAccepted[key] == "" {
			return errLicenseRequired
		}
	}
	if len(missing) > 0 {
		return errcode.With(errcode.MissingDownloads, fmt.Errorf("missing downloads: %s", strings.Join(missing, ", ")))
	}
	return nil
}

func (a *app) refuseStart(name config.Flow, err error) {
	a.mu.Lock()
	if !a.flows[name].status.active() {
		a.flows[name].status = flowError(err)
	}
	a.mu.Unlock()
	a.events.publish(name, pipeline.Event{Kind: pipeline.KindError, Code: errcode.Of(err), Text: err.Error()})
}

func (a *app) stop(name config.Flow) {
	a.mu.Lock()
	run := a.flows[name]
	active := run.status.active()
	if run.cancel != nil {
		run.cancel()
	}
	a.mu.Unlock()
	if run.cancel != nil {
		<-run.done
	}
	a.mu.Lock()
	run.status = flowState{State: flowStopped}
	a.mu.Unlock()
	if active {
		a.emit(name, kindState, string(flowStopped))
	}
}

type flowAction string

const (
	// flowStart enables a flow and requests a run.
	flowStart flowAction = "start"
	// flowStop disables a flow and stops its run.
	flowStop flowAction = "stop"
)

func (a *app) changeFlow(name config.Flow, action flowAction) error {
	a.operations.Lock()
	defer a.operations.Unlock()
	a.reloadSettingsLocked()
	a.mu.Lock()
	s := cloneSettings(a.settings)
	settingsError := a.settingsError
	var startErr error
	if action == flowStart {
		startErr = a.checkStart(name, s)
	}
	a.mu.Unlock()
	if settingsError != "" && action != flowStop && errcode.Of(startErr) != errcode.InstancePending {
		return fmt.Errorf("save valid settings before changing a flow: %s", settingsError)
	}
	if startErr != nil {
		a.refuseStart(name, startErr)
		return startErr
	}
	s.Flows.SetEnabled(name, action == flowStart)
	var saveErr error
	if settingsError == "" {
		saveErr = a.writeSettings(s)
		if saveErr != nil && action == flowStart {
			return saveErr
		}
	}
	a.mu.Lock()
	a.settings = s
	a.mu.Unlock()
	a.emit("", kindSettings, "")
	if action == flowStop {
		a.stop(name)
		return saveErr
	}
	return a.start(name, s)
}
