package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/motoki317/vrc-tsuyaku/internal/asr"
	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/glossary"
	"github.com/motoki317/vrc-tsuyaku/internal/pipeline"
	"github.com/motoki317/vrc-tsuyaku/internal/translate"
)

// flowNeeds holds every setting that a flow reads only when it starts, so a change to one restarts the flow.
type flowNeeds struct {
	flowModels
	microphone, chatboxAddress string
}

// flowModels holds the artifact IDs of the models that a flow loads.
type flowModels struct {
	recognizer, translator string
}

func needsOf(name config.Flow, s config.Settings) flowNeeds {
	spoken, _ := s.Flows.Languages(name)
	language, _ := catalog.Spoken(spoken)
	translator, _ := catalog.LookupTranslator(s.Translator)
	needs := flowNeeds{flowModels: flowModels{recognizer: language.Recognizer, translator: translator.Artifact}}
	if name == config.Self {
		needs.microphone, needs.chatboxAddress = s.Flows.Self.Microphone, s.Chatbox.Address
	}
	return needs
}

// models owns what stays open between runs of the flows.
// Callers must stop the flows that use a part before they close it.
type models struct {
	artifactDir func(id string) string
	// turn is a channel so that stop can cancel a flow that waits for it.
	turn         chan struct{}
	engine       *asr.Engine
	translator   *translate.Supervisor
	queue        *chatbox.Queue
	queueAddress string
}

func (m *models) prepare(ctx context.Context, name config.Flow, needs flowNeeds) (stages pipeline.Stages, err error) {
	select {
	case m.turn <- struct{}{}:
	case <-ctx.Done():
		return pipeline.Stages{}, ctx.Err()
	}
	defer func() { <-m.turn }()
	if err := ctx.Err(); err != nil {
		return pipeline.Stages{}, err
	}
	if m.engine == nil {
		m.engine, err = asr.NewEngine(catalog.ORTLibrary(m.artifactDir(catalog.ONNXRuntime)))
		if err != nil {
			return pipeline.Stages{}, err
		}
	}
	silero, releaseSilero, err := m.engine.LoadSilero(catalog.SileroModel(m.artifactDir(catalog.Silero)))
	if err != nil {
		return pipeline.Stages{}, err
	}
	var releaseRecognizer func()
	stages.Close = func() {
		if releaseRecognizer != nil {
			releaseRecognizer()
		}
		releaseSilero()
	}
	var recognizer asr.Recognizer
	switch needs.recognizer {
	case catalog.Haas:
		recognizer, releaseRecognizer, err = m.engine.LoadHaas(catalog.HaasBundle(m.artifactDir(catalog.Haas)))
	case catalog.Parakeet, catalog.ParakeetV3:
		recognizer, releaseRecognizer, err = m.engine.LoadParakeet(catalog.ParakeetBundle(needs.recognizer, m.artifactDir(needs.recognizer)))
	default:
		err = fmt.Errorf("unsupported recognizer %q", needs.recognizer)
	}
	if err != nil {
		return stages, err
	}
	if m.translator == nil {
		m.translator, err = translate.New(catalog.LlamaServer(m.artifactDir(catalog.LlamaCPP)), catalog.PLaMoModel(needs.translator, m.artifactDir(needs.translator)))
		if err != nil {
			return stages, err
		}
	}
	if err = m.translator.Start(ctx); err != nil {
		return stages, err
	}
	if name == config.Self {
		if err = m.connectChatbox(needs.chatboxAddress); err != nil {
			return stages, err
		}
		stages.Send = m.queue.Send
		stages.WaitForToken = m.queue.Wait
		stages.TryPartial = m.queue.TryPartial
	}
	stages.Probability = silero.NewStream().Probability
	stages.Recognize = func(ctx context.Context, samples []float32, settings pipeline.PhraseSettings) (string, error) {
		return recognizer.Transcribe(ctx, samples, glossary.Words(settings.Terms))
	}
	bind := func(history *translate.History) pipeline.Translator {
		return func(ctx context.Context, phrase string, settings pipeline.PhraseSettings) (string, error) {
			return m.translator.Translate(ctx, settings.SourceLang, settings.TargetLang, phrase, settings.Terms, history)
		}
	}
	stages.TranslatePartial = bind(nil)
	stages.Translate = bind(&translate.History{Slot: slices.Index(config.FlowNames(), name)})
	return stages, nil
}

func (m *models) connectChatbox(address string) (err error) {
	if m.queue != nil {
		if m.queueAddress == address {
			return nil
		}
		_ = m.queue.Close()
	}
	m.queueAddress = address
	m.queue, err = chatbox.New(address)
	return err
}

// run ends the flow with an error if the translator exits.
func (m *models) run(ctx context.Context, stages pipeline.Stages) error {
	ctx, cancel := context.WithCancelCause(ctx)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		if err := m.translator.Wait(ctx); err != nil {
			cancel(err)
		}
	}()
	err := pipeline.Run(ctx, stages)
	cancel(nil)
	<-watched
	return err
}

// closeTranslator forgets the translator even on an error, so that the next flow loads the new model.
func (m *models) closeTranslator() error {
	if m.translator == nil {
		return nil
	}
	err := m.translator.Close()
	m.translator = nil
	return err
}

// unload releases the file handles of idle models. It keeps a translator that did not stop, so that a retry can stop it.
func (m *models) unload() error {
	if m.engine != nil {
		m.engine.Close()
		m.engine = nil
	}
	if m.translator != nil {
		if err := m.translator.Close(); err != nil {
			return err
		}
		m.translator = nil
	}
	return nil
}

func (m *models) close() error {
	err := m.unload()
	if m.queue != nil {
		err = errors.Join(err, m.queue.Close())
	}
	return err
}
