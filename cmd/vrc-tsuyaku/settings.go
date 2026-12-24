package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
	"github.com/motoki317/vrc-tsuyaku/internal/glossary"
	"github.com/motoki317/vrc-tsuyaku/internal/pipeline"
)

// settingsPollInterval keeps external edits responsive without a file watcher for each OS.
const settingsPollInterval = 250 * time.Millisecond

type settingsFileState struct {
	modified time.Time
	size     int64
	error    string
}

func (a *app) statSettings() settingsFileState {
	root, err := os.OpenRoot(a.dir)
	if errors.Is(err, os.ErrNotExist) {
		return settingsFileState{}
	}
	if err != nil {
		return settingsFileState{error: err.Error()}
	}
	defer root.Close()
	info, err := root.Stat(config.SettingsFilename)
	if errors.Is(err, os.ErrNotExist) {
		return settingsFileState{}
	}
	if err != nil {
		return settingsFileState{error: err.Error()}
	}
	return settingsFileState{modified: info.ModTime(), size: info.Size()}
}

// Callers must hold operations so a poll cannot mistake an app write for an external edit.
func (a *app) writeSettings(s config.Settings) error {
	written, err := config.Save(a.dir, s)
	if err != nil {
		return err
	}
	stamp := a.statSettings()
	saved, err := config.ReadFile(a.dir)
	// An external writer can replace the file between Save and Stat.
	if err == nil && bytes.Equal(saved, written) && stamp == a.statSettings() {
		a.settingsFile = stamp
		a.fileDigest = sha256.Sum256(written)
	}
	a.mu.Lock()
	a.settingsError = ""
	a.mu.Unlock()
	return nil
}

func (a *app) watchSettings() {
	a.background.Go(func() {
		ticker := time.NewTicker(settingsPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.operations.Lock()
				a.reloadSettingsLocked()
				a.operations.Unlock()
			}
		}
	})
}

func (a *app) reloadSettingsLocked() {
	stamp := a.statSettings()
	if stamp == a.settingsFile {
		return
	}
	data, err := config.ReadFile(a.dir)
	a.reloadSettingsFile(stamp, data, err)
}

func (a *app) reloadSettingsFile(stamp settingsFileState, data []byte, err error) {
	if a.ctx.Err() != nil {
		return
	}
	var s config.Settings
	if err == nil {
		s, err = config.Decode(a.dir, data)
	}
	if stamp != a.statSettings() {
		return
	}
	a.settingsFile = stamp
	a.fileDigest = sha256.Sum256(data)
	if err != nil {
		message := withDataDirHint(err).Error()
		a.mu.Lock()
		a.settingsError = message
		a.mu.Unlock()
		a.emit("", pipeline.KindError, message)
		return
	}
	a.applySettings(a.preserveControls(s))
}

func cloneSettings(s config.Settings) config.Settings {
	s.Glossary = append([]glossary.Entry{}, s.Glossary...)
	s.LicensesAccepted = maps.Clone(s.LicensesAccepted)
	return s
}

// settingsETag also differs after a flow switch, which costs the page one more read before it saves.
func settingsETag(s config.Settings) string {
	data, _ := json.Marshal(s)
	return fmt.Sprintf(`"%x"`, sha256.Sum256(data))
}

// saveSettings takes the ETag of the settings that the change is based on. An empty one skips that check.
func (a *app) saveSettings(s config.Settings, basedOn string) error {
	a.operations.Lock()
	defer a.operations.Unlock()
	stamp := a.statSettings()
	data, err := config.ReadFile(a.dir)
	if stamp != a.settingsFile || (err == nil && sha256.Sum256(data) != a.fileDigest) || stamp != a.statSettings() {
		a.reloadSettingsFile(stamp, data, err)
		return errcode.With(errcode.SettingsChanged, errors.New("settings changed on disk: reload and retry"))
	}
	if err != nil {
		return err
	}
	a.mu.Lock()
	current := settingsETag(a.settings)
	a.mu.Unlock()
	if basedOn != "" && basedOn != current {
		return errcode.With(errcode.SettingsChanged, errors.New("settings changed in another page: reload and retry"))
	}
	s = a.preserveControls(s)
	if err := a.writeSettings(s); err != nil {
		return err
	}
	a.applySettings(s)
	return nil
}

func (a *app) preserveControls(s config.Settings) config.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	s.LicensesAccepted = maps.Clone(a.settings.LicensesAccepted)
	for _, name := range config.FlowNames() {
		s.Flows.SetEnabled(name, a.settings.Flows.Enabled(name))
	}
	return s
}

func (a *app) applySettings(s config.Settings) {
	a.mu.Lock()
	old := a.settings
	var restart []config.Flow
	for _, name := range config.FlowNames() {
		before, after := needsOf(name, old), needsOf(name, s)
		status := a.flows[name].status
		waiting := s.Flows.Enabled(name) && status.waitingForModel()
		if (status.active() && before != after) || (waiting && before.flowModels != after.flowModels) {
			restart = append(restart, name)
		}
	}
	a.mu.Unlock()
	// Finish old phrases before publishing settings that need another model.
	for _, name := range restart {
		a.stop(name)
	}
	if old.Translator != s.Translator {
		if err := a.models.closeTranslator(); err != nil {
			a.emitError(err)
		}
	}
	a.mu.Lock()
	for _, name := range config.FlowNames() {
		oldSource, oldTarget := old.Flows.Languages(name)
		source, target := s.Flows.Languages(name)
		templateChanged := name == config.Self && old.Chatbox.Template != s.Chatbox.Template
		if templateChanged || old.Flows.Streaming(name) != s.Flows.Streaming(name) ||
			oldSource != source || oldTarget != target || !slices.Equal(old.Glossary, s.Glossary) {
			a.flows[name].partials.Configure(s.Flows.Streaming(name))
		}
	}
	a.settings = cloneSettings(s)
	a.settingsError = ""
	a.mu.Unlock()
	for _, name := range restart {
		_ = a.start(name, s)
	}
	a.emit("", kindSettings, "")
}
