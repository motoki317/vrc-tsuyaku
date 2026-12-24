package main

import (
	"maps"
	"math"
	"slices"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/glossary"
)

func (a *app) snapshot() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	flows := make(map[config.Flow]flowState)
	for name, run := range a.flows {
		flows[name] = run.status
	}
	type bounds struct {
		Min float64 `json:"min"`
		Max float64 `json:"max"`
	}
	reading := map[string]bounds{
		"base":   {chatbox.MinReadingBaseSeconds, chatbox.MaxReadingBaseSeconds},
		"factor": {chatbox.MinReadingFactor, chatbox.MaxReadingFactor},
	}
	templates := map[string]string{
		"coded":       chatbox.DefaultTemplate,
		"translation": chatbox.TranslationTemplate,
		"plain":       chatbox.PlainTemplate,
	}
	return struct {
		Chatbox       bool                      `json:"chatbox"`
		Launch        string                    `json:"launch"`
		App           appInfo                   `json:"app"`
		Update        updateState               `json:"update"`
		Settings      config.Settings           `json:"settings"`
		SettingsETag  string                    `json:"settingsETag"`
		SettingsError string                    `json:"settingsError,omitempty"`
		Artifacts     map[string]artifactState  `json:"artifacts"`
		Flows         map[config.Flow]flowState `json:"flows"`
		Languages     catalog.LanguageCatalog   `json:"languages"`
		GlossaryLimit int                       `json:"glossaryLimit"`
		Templates     map[string]string         `json:"templates"`
		Reading       map[string]bounds         `json:"reading"`
		CutLevel      bounds                    `json:"cutLevel"`
		Instance      instanceState             `json:"instance"`
	}{a.chatbox.Enabled(), a.launch, a.info, a.update, cloneSettings(a.settings), settingsETag(a.settings), a.settingsError, maps.Clone(a.artifacts), flows, catalog.Languages(), glossary.MaxEntries, templates, reading, bounds{config.MinCutLevelDB, config.MaxCutLevelDB},
		instanceState{State: a.instance.State, Others: slices.Clone(a.instance.Others)}}
}

// levels keeps capture-window updates out of the event stream so they cannot crowd phrases out of its history.
func (a *app) levels() map[config.Flow]float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	levels := make(map[config.Flow]float64)
	for name, run := range a.flows {
		if level := math.Float64frombits(run.level.Load()); !math.IsNaN(level) {
			levels[name] = level
		}
	}
	return levels
}
