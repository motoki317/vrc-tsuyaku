// Package config reads and saves settings in the caller's data directory.
package config

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
	"github.com/motoki317/vrc-tsuyaku/internal/glossary"
)

const SettingsFilename = "settings.yaml"

// MaxSettingsJSONBytes reserves 64 KiB for other settings and 256 bytes per entry for JSON keys, language codes and separators.
// The cap applies before validation, so language codes can contain JSON escapes.
// The source word, target word and reading can each use 12 bytes per code point as a JSON surrogate pair.
const MaxSettingsJSONBytes = 64<<10 + glossary.MaxEntries*(3*glossary.MaxRunes*12+256)

// ErrInvalidSettings marks validation failures returned by Save.
var ErrInvalidSettings = errors.New("invalid settings")

// Settings is the complete settings.yaml document. Saving rewrites it and removes comments.
// The HTTP API uses Go field names for JSON, while the file uses the YAML tags.
type Settings struct {
	UI               UI                `yaml:"ui"`
	Translator       string            `yaml:"translator"`
	Flows            Flows             `yaml:"flows"`
	Chatbox          Chatbox           `yaml:"chatbox"`
	Glossary         []glossary.Entry  `yaml:"glossary,omitempty"`
	LicensesAccepted map[string]string `yaml:"licenses_accepted"`
}

type UI struct {
	Language string `yaml:"language"`
}

// Flow identifies a flow in the HTTP API and event stream.
type Flow string

const (
	// Self captures the player's microphone and sends translations to VRChat's chatbox.
	Self Flow = "self"
	// World captures VRChat's audio and shows translations on the web page.
	World Flow = "world"
)

// FlowNames returns the flows in startup and validation order.
func FlowNames() []Flow {
	return []Flow{Self, World}
}

type Flows struct {
	Self  SelfFlow  `yaml:"self"`
	World WorldFlow `yaml:"world"`
}

// Both flows keep the partials key because v0.6.0 rejects unknown YAML fields.
type SelfFlow struct {
	Enabled    bool    `yaml:"enabled"`
	Streaming  bool    `yaml:"partials,omitempty"`
	Microphone string  `yaml:"microphone"`
	Spoken     string  `yaml:"spoken"`
	Target     string  `yaml:"target"`
	CutLevel   float64 `yaml:"cut_level,omitempty"`
}

type WorldFlow struct {
	Enabled   bool    `yaml:"enabled"`
	Streaming bool    `yaml:"partials,omitempty"`
	Spoken    string  `yaml:"spoken"`
	Target    string  `yaml:"target"`
	CutLevel  float64 `yaml:"cut_level,omitempty"`
}

func (f Flows) Enabled(name Flow) bool {
	if name == Self {
		return f.Self.Enabled
	}
	return f.World.Enabled
}

func (f *Flows) SetEnabled(name Flow, enabled bool) {
	if name == Self {
		f.Self.Enabled = enabled
	} else {
		f.World.Enabled = enabled
	}
}

func (f Flows) Languages(name Flow) (spoken, target string) {
	if name == Self {
		return f.Self.Spoken, f.Self.Target
	}
	return f.World.Spoken, f.World.Target
}

func (f Flows) Streaming(name Flow) bool {
	if name == Self {
		return f.Self.Streaming
	}
	return f.World.Streaming
}

func (f Flows) CutLevel(name Flow) float64 {
	if name == Self {
		return f.Self.CutLevel
	}
	return f.World.CutLevel
}

// Chatbox controls OSC output and reading time. The world flow uses the same
// reading settings with the default template to group phrases on the page.
type Chatbox struct {
	Address       string  `yaml:"address"`
	Template      string  `yaml:"template"`
	ReadingBase   float64 `yaml:"reading_base_seconds"`
	ReadingFactor float64 `yaml:"reading_factor"`
}

// Defaults leaves both flows stopped and uses the local VRChat address.
func Defaults() Settings {
	return Settings{
		Translator: catalog.DefaultTranslator(),
		Flows: Flows{
			Self:  SelfFlow{Spoken: catalog.Japanese, Target: catalog.English},
			World: WorldFlow{Spoken: catalog.English, Target: catalog.Japanese},
		},
		Chatbox: Chatbox{
			Address: "127.0.0.1:9000", Template: chatbox.DefaultTemplate,
			ReadingBase: chatbox.DefaultReadingBaseSeconds, ReadingFactor: chatbox.DefaultReadingFactor,
		},
		Glossary:         []glossary.Entry{},
		LicensesAccepted: make(map[string]string),
	}
}

// Manual cut levels are in dBFS.
// Omitted cut levels use zero to retain automatic gain.
const (
	MinCutLevelDB = -80
	MaxCutLevelDB = -10
)

// Validate rejects unsupported languages, invalid destinations and invalid acceptance timestamps.
func (s Settings) Validate() error {
	if _, ok := catalog.LookupTranslator(s.Translator); !ok {
		return fmt.Errorf("translator: unsupported translator %q", s.Translator)
	}
	if s.UI.Language != "" && s.UI.Language != "en" && s.UI.Language != "ja" {
		return fmt.Errorf("ui.language: unsupported language %q", s.UI.Language)
	}
	for _, name := range FlowNames() {
		spoken, target := s.Flows.Languages(name)
		language, ok := catalog.Spoken(spoken)
		if !ok || (name == Self && language.Auto) {
			return fmt.Errorf("flows.%s.spoken: unsupported language %q", name, spoken)
		}
		if !catalog.IsTarget(target) {
			return fmt.Errorf("flows.%s.target: unsupported language %q", name, target)
		}
		if cut := s.Flows.CutLevel(name); cut != 0 && !(cut >= MinCutLevelDB && cut <= MaxCutLevelDB) {
			return fmt.Errorf("flows.%s.cut_level: must be 0 (automatic) or between %d and %d dBFS", name, MinCutLevelDB, MaxCutLevelDB)
		}
	}
	if _, err := chatbox.ParseAddress(s.Chatbox.Address); err != nil {
		return err
	}
	if err := chatbox.ValidateTemplate(s.Chatbox.Template); err != nil {
		return fmt.Errorf("chatbox.template: %w", err)
	}
	if err := ValidateReadingTime(s.Chatbox.ReadingBase, s.Chatbox.ReadingFactor, "chatbox.reading_base_seconds", "chatbox.reading_factor"); err != nil {
		return err
	}
	if err := glossary.Validate(s.Glossary); err != nil {
		return err
	}
	for key, value := range s.LicensesAccepted {
		if key == "" {
			return errors.New("license acceptance key must not be empty")
		}
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			return fmt.Errorf("licenses_accepted[%q]: %w", key, err)
		}
	}
	return nil
}

func ValidateReadingTime(baseSeconds, factor float64, baseField, factorField string) error {
	if !(baseSeconds >= chatbox.MinReadingBaseSeconds && baseSeconds <= chatbox.MaxReadingBaseSeconds) {
		return fmt.Errorf("%s: must be between %g and %g seconds", baseField, chatbox.MinReadingBaseSeconds, chatbox.MaxReadingBaseSeconds)
	}
	if !(factor >= chatbox.MinReadingFactor && factor <= chatbox.MaxReadingFactor) {
		return fmt.Errorf("%s: must be between %g and %g", factorField, chatbox.MinReadingFactor, chatbox.MaxReadingFactor)
	}
	return nil
}

// Load uses defaults for a missing file or field. Unknown keys fail with their YAML line number.
// It does not create the data directory.
func Load(dataDir string) (Settings, error) {
	b, err := ReadFile(dataDir)
	if err != nil {
		return Defaults(), err
	}
	return Decode(dataDir, b)
}

// ReadFile returns nil for a missing settings file.
func ReadFile(dataDir string) ([]byte, error) {
	root, err := os.OpenRoot(dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, settingsError(dataDir, err)
	}
	defer root.Close()
	b, err := root.ReadFile(SettingsFilename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, settingsError(dataDir, err)
	}
	return b, nil
}

// Decode applies the same defaults and validation as Load to one snapshot.
func Decode(dataDir string, b []byte) (Settings, error) {
	s := Defaults()
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return s, settingsError(dataDir, err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("expected one YAML document")
		}
		return s, settingsError(dataDir, err)
	}
	if s.LicensesAccepted == nil {
		s.LicensesAccepted = make(map[string]string)
	}
	if s.Glossary == nil {
		s.Glossary = []glossary.Entry{}
	}
	if err := s.Validate(); err != nil {
		return s, settingsError(dataDir, err)
	}
	return s, nil
}

// Save validates settings and atomically replaces settings.yaml, returning the written bytes.
// On failure the old settings remain in place.
func Save(dataDir string, s Settings) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, settingsError(dataDir, fmt.Errorf("%w: %w", ErrInvalidSettings, err))
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return nil, settingsError(dataDir, err)
	}
	if err := writeFile(dataDir, b); err != nil {
		return nil, err
	}
	return b, nil
}

func writeFile(dataDir string, b []byte) (err error) {
	defer func() { err = errcode.With(errcode.DiskWrite, err) }()
	if err = os.MkdirAll(dataDir, 0o755); err != nil {
		return settingsError(dataDir, err)
	}
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return settingsError(dataDir, err)
	}
	defer root.Close()
	tmp := ".settings-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return settingsError(dataDir, err)
	}
	defer func() { _ = root.Remove(tmp) }()
	_, writeErr := f.Write(b)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if err = errors.Join(writeErr, closeErr); err != nil {
		return settingsError(dataDir, err)
	}
	if err = root.Rename(tmp, SettingsFilename); err != nil {
		return settingsError(dataDir, err)
	}
	return nil
}

func settingsError(dir string, err error) error {
	return fmt.Errorf("settings %s: %w", filepath.Join(dir, SettingsFilename), err)
}
