package config

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
	"github.com/motoki317/vrc-tsuyaku/internal/glossary"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
)

func TestGlossaryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := Defaults()
	s.Glossary = []glossary.Entry{
		{SourceLang: "ja", Source: "桔梗", TargetLang: "en", Target: "Kikyo", Reading: "ききょう"},
		{SourceLang: "en", Source: "Manuka", TargetLang: "ja", Target: "マヌカ"},
		{SourceLang: "fr", Source: "word", TargetLang: "de", Target: "Wort"},
	}
	if _, err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("glossary round trip: %+v, %v", got.Glossary, err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"glossary:", "source_lang:", "source:", "target_lang:", "target:"} {
		if !strings.Contains(string(body), key) {
			t.Fatalf("YAML lacks %q: %s", key, body)
		}
	}
	if strings.Count(string(body), "reading:") != 1 {
		t.Fatalf("empty readings must be omitted: %s", body)
	}
}

func TestEmptyGlossary(t *testing.T) {
	for _, body := range []string{"", "glossary: []\n", "glossary: null\n"} {
		t.Run(body, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := Load(dir)
			if err != nil || got.Glossary == nil || !reflect.DeepEqual(got, Defaults()) {
				t.Fatalf("empty glossary differs from defaults: %+v, %v", got.Glossary, err)
			}
			for _, entries := range [][]glossary.Entry{nil, {}} {
				got.Glossary = entries
				if _, err := Save(dir, got); err != nil {
					t.Fatal(err)
				}
				saved, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
				if err != nil || strings.Contains(string(saved), "glossary") {
					t.Fatalf("empty glossary not omitted: %s, %v", saved, err)
				}
				loaded, err := Load(dir)
				if err != nil || !reflect.DeepEqual(loaded, Defaults()) {
					t.Fatalf("empty glossary changed on reload: %+v, %v", loaded.Glossary, err)
				}
			}
		})
	}
}

func TestGlossaryValidationAtLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	s := Defaults()
	if _, err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	s.Glossary = []glossary.Entry{{SourceLang: "en", Source: "word", TargetLang: "ja", Target: "単語", Reading: "word"}}
	_, err := Save(dir, s)
	if !errors.Is(err, ErrInvalidSettings) || errcode.Of(err) != errcode.GlossaryReading {
		t.Fatal("Save lost the glossary validation error", err)
	}
	if loaded, err := Load(dir); err != nil || !reflect.DeepEqual(loaded, Defaults()) {
		t.Fatal("invalid glossary replaced saved settings", loaded, err)
	}
	for _, body := range []string{
		"glossary: [{source_lang: en, source: word, target_lang: ja, target: 単語, reading: word}]\n",
		"glossary: [{source_lang: en, source: word, target_lang: ja, target: 単語, typo: value}]\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Fatal("invalid glossary loaded", body)
		} else if !strings.Contains(body, "typo") {
			location := errcode.LocationOf(err)
			if errcode.Of(err) != errcode.GlossaryReading || location == nil || location.Index != 0 || location.Field != "Reading" {
				t.Fatalf("Load lost the glossary error's location: %v (%+v)", err, location)
			}
		}
	}
}

func TestLoadDefaultsAndPartial(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	got, err := Load(dir)
	if err != nil || !reflect.DeepEqual(got, Defaults()) {
		t.Fatalf("missing: %+v, %v", got, err)
	}
	if got.Flows.Self.Enabled || got.Flows.World.Enabled {
		t.Fatal("default settings must not start capture")
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("Load created directory: %v", err)
	}
	if err = os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"", "flows:\n  self:\n    microphone: endpoint\n  world:\n    enabled: true\n"} {
		if err = os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err = Load(dir)
		if err != nil || got.Flows.Self.Enabled || got.Chatbox.Address != "127.0.0.1:9000" {
			t.Fatalf("partial: %+v, %v", got, err)
		}
		if got.Flows.Self.Spoken != "ja" || got.Flows.Self.Target != "en" || got.Flows.World.Spoken != "en" || got.Flows.World.Target != "ja" {
			t.Fatalf("missing language defaults: %+v", got.Flows)
		}
		if got.Chatbox.Template != chatbox.DefaultTemplate {
			t.Fatalf("missing template default: %q", got.Chatbox.Template)
		}
		if got.UI.Language != "" {
			t.Fatal("missing UI language must follow the browser", got.UI)
		}
		if got.Flows.Self.CutLevel != 0 || got.Flows.World.CutLevel != 0 {
			t.Fatal("missing cut level must select automatic gain", got.Flows)
		}
		if got.Translator != catalog.Translator08B {
			t.Fatal("missing translator must default to 0.8B", got.Translator)
		}
		if body != "" && (got.Flows.Self.Microphone != "endpoint" || !got.Flows.World.Enabled) {
			t.Fatalf("fields missing: %+v", got)
		}
	}
}

func TestCutLevelSettings(t *testing.T) {
	for _, flow := range []string{"self", "world"} {
		for _, cut := range []float64{0, -80, -79, -50, -41.5, -10, -80.001, -9.999, -1, 1, math.NaN(), math.Inf(-1), math.Inf(1)} {
			t.Run(flow+"/"+fmt.Sprint(cut), func(t *testing.T) {
				s := Defaults()
				if flow == "self" {
					s.Flows.Self.CutLevel = cut
				} else {
					s.Flows.World.CutLevel = cut
				}
				dir := t.TempDir()
				_, err := Save(dir, s)
				valid := cut == 0 || (cut >= -80 && cut <= -10)
				if !valid {
					if !errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), "flows."+flow+".cut_level") {
						t.Fatal("invalid cut level", cut, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				got, err := Load(dir)
				if err != nil || !reflect.DeepEqual(got, s) || got.Flows.CutLevel(Flow(flow)) != cut {
					t.Fatal("cut level round trip", got, err)
				}
				body, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
				if err != nil {
					t.Fatal(err)
				}
				if cut == 0 && strings.Contains(string(body), "cut_level:") {
					t.Fatal("automatic cut levels must be omitted", string(body))
				}
				if cut != 0 && !strings.Contains(string(body), fmt.Sprintf("cut_level: %g\n", cut)) {
					t.Fatal("cut_level YAML key missing", string(body), err)
				}
			})
		}
		for _, cut := range []string{".nan", ".inf", "-.inf", "-81", "-9", "1"} {
			t.Run(flow+"/yaml/"+cut, func(t *testing.T) {
				dir := t.TempDir()
				body := fmt.Sprintf("flows: {%s: {cut_level: %s}}\n", flow, cut)
				if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "flows."+flow+".cut_level") {
					t.Fatal("loaded invalid cut level", cut, err)
				}
			})
		}
	}
}

func TestChatboxReadingSettings(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		fields       string
		base, factor float64
	}{
		{"template: '{{.Original}}'", 2, 2},
		{"reading_base_seconds: 1", 1, 2},
		{"reading_factor: 1", 2, 1},
		{"reading_base_seconds: 10, reading_factor: 8", 10, 8},
		{"reading_base_seconds: 3.5, reading_factor: 2.7", 3.5, 2.7},
	} {
		body := "chatbox: {" + tc.fields + "}\n"
		if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Load(dir)
		if err != nil || s.Chatbox.ReadingBase != tc.base || s.Chatbox.ReadingFactor != tc.factor {
			t.Fatalf("load %q: chatbox = %+v, err = %v", tc.fields, s.Chatbox, err)
		}
		if _, err := Save(dir, s); err != nil {
			t.Fatal(err)
		}
		if saved, err := Load(dir); err != nil || saved.Chatbox != s.Chatbox {
			t.Fatalf("round trip %q: chatbox = %+v, err = %v", tc.fields, saved.Chatbox, err)
		}
	}
}

func TestInvalidChatboxReadingSettings(t *testing.T) {
	for _, tc := range []struct {
		key          string
		base, factor float64
	}{
		{"reading_base_seconds", 0, 2},
		{"reading_base_seconds", 0.999, 2},
		{"reading_base_seconds", 10.001, 2},
		{"reading_base_seconds", math.NaN(), 2},
		{"reading_factor", 2, 0},
		{"reading_factor", 2, 0.999},
		{"reading_factor", 2, 8.001},
		{"reading_factor", 2, math.NaN()},
	} {
		s := Defaults()
		s.Chatbox.ReadingBase, s.Chatbox.ReadingFactor = tc.base, tc.factor
		if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "chatbox."+tc.key) {
			t.Errorf("validate base %g, factor %g: %v", tc.base, tc.factor, err)
		}
	}
}

func TestTranslatorSettings(t *testing.T) {
	dir := t.TempDir()
	for _, translator := range catalog.Translators() {
		s := Defaults()
		s.Translator = translator.ID
		if _, err := Save(dir, s); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if err != nil || !reflect.DeepEqual(got, s) {
			t.Fatal(got, err)
		}
		body, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
		if err != nil || !strings.Contains(string(body), "translator: "+translator.ID+"\n") {
			t.Fatal("translator YAML key differs", err)
		}
	}
	for _, translator := range []string{"", "unknown", catalog.PLaMo, catalog.PLaMo08B} {
		s := Defaults()
		s.Translator = translator
		if _, err := Save(dir, s); !errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), "translator") {
			t.Fatalf("accepted unsupported translator %q: %v", translator, err)
		}
	}
	for _, body := range []string{"translator: unknown\n", "translator: ''\n"} {
		if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "translator") {
			t.Fatalf("loaded unsupported translator: %v", err)
		}
	}
}

func TestUILanguage(t *testing.T) {
	dir := t.TempDir()
	for _, language := range []string{"", "en", "ja"} {
		s := Defaults()
		s.UI.Language = language
		if _, err := Save(dir, s); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if err != nil || !reflect.DeepEqual(got, s) {
			t.Fatal(got, err)
		}
	}
	s := Defaults()
	s.UI.Language = "fr"
	if _, err := Save(dir, s); !errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), "ui.language") {
		t.Fatalf("accepted unsupported UI language: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte("ui: {language: JA}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "ui.language") {
		t.Fatalf("loaded unsupported UI language: %v", err)
	}
}

func TestChatboxTemplateSettings(t *testing.T) {
	dir := t.TempDir()
	s := Defaults()
	for _, format := range []string{"{{.Translation}}", "", "[{{.SourceLang}}] {{.Original}}\n{{.Translation}}", `{{if .Original}}{{index .Original 3}}{{end}}`} {
		s.Chatbox.Template = format
		if _, err := Save(dir, s); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if err != nil || !reflect.DeepEqual(got, s) {
			t.Fatal(got, err)
		}
	}
	before, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"{{", "[{{.SourceLang}}] {{.Orignal}}"} {
		s.Chatbox.Template = format
		if _, err := Save(dir, s); !errors.Is(err, ErrInvalidSettings) || !errors.Is(err, chatbox.ErrTemplate) || !strings.Contains(err.Error(), "chatbox.template") {
			t.Fatalf("accepted invalid template %q: %v", format, err)
		}
		after, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
		if err != nil || string(after) != string(before) {
			t.Fatal("invalid template replaced settings", err)
		}
	}
}

func TestLoadRejectsTemplateFieldTypo(t *testing.T) {
	dir := t.TempDir()
	body := "chatbox: {template: '[{{.SourceLang}}] {{.Orignal}}'}\n"
	if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); !errors.Is(err, chatbox.ErrTemplate) || !strings.Contains(err.Error(), "chatbox.template") || !strings.Contains(err.Error(), "Orignal") {
		t.Fatalf("accepted template field typo at load: %v", err)
	}
}

func TestMVPMigrationAndLanguageRoundTrip(t *testing.T) {
	dir := t.TempDir()
	body := "flows:\n  self: {enabled: true, microphone: endpoint}\n  world: {enabled: true}\nchatbox: {address: '127.0.0.1:47123'}\nlicenses_accepted: {example: '2026-11-09T01:02:03Z'}\n"
	if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.Flows.Self.Enabled, want.Flows.World.Enabled = true, true
	want.Flows.Self.Microphone = "endpoint"
	want.Chatbox.Address = "127.0.0.1:47123"
	want.LicensesAccepted["example"] = "2026-11-09T01:02:03Z"
	if !reflect.DeepEqual(s, want) {
		t.Fatalf("migration: %+v, want %+v", s, want)
	}
	s.Flows.Self.Spoken, s.Flows.Self.Target = "en", "ja-easy"
	s.Flows.World.Spoken, s.Flows.World.Target = "ja", "zh-hans"
	if _, err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("language round trip: %+v, %v", got, err)
	}
}

func TestLanguageValidation(t *testing.T) {
	for _, code := range catalog.Languages().Targets {
		s := Defaults()
		s.Flows.Self.Target, s.Flows.World.Target = code, code
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ field, code string }{
		{"spoken", ""}, {"spoken", "cs"}, {"spoken", "da"}, {"spoken", "el"}, {"spoken", "fi"},
		{"spoken", "mt"}, {"spoken", "ro"}, {"spoken", "uk"}, {"spoken", "ja-easy"}, {"spoken", "JA"},
		{"target", ""}, {"target", "auto"}, {"target", "invalid"}, {"target", "zh"},
	} {
		for _, name := range []string{"self", "world"} {
			t.Run(name+"/"+tc.field+"/"+tc.code, func(t *testing.T) {
				s := Defaults()
				if name == "self" {
					if tc.field == "spoken" {
						s.Flows.Self.Spoken = tc.code
					} else {
						s.Flows.Self.Target = tc.code
					}
				} else {
					if tc.field == "spoken" {
						s.Flows.World.Spoken = tc.code
					} else {
						s.Flows.World.Target = tc.code
					}
				}
				if _, err := Save(t.TempDir(), s); !errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), "flows."+name+"."+tc.field) {
					t.Fatalf("invalid language: %v", err)
				}
			})
		}
	}
}

func TestSpokenLanguageRoundTrip(t *testing.T) {
	for _, language := range catalog.Languages().Spoken {
		for _, flow := range []string{"self", "world"} {
			t.Run(flow+"/"+language.Code, func(t *testing.T) {
				s := Defaults()
				if flow == "self" {
					s.Flows.Self.Spoken = language.Code
				} else {
					s.Flows.World.Spoken = language.Code
				}
				dir := t.TempDir()
				_, err := Save(dir, s)
				if flow == "self" && language.Auto {
					if !errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), "flows.self.spoken") {
						t.Fatalf("self auto: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				got, err := Load(dir)
				if err != nil || !reflect.DeepEqual(got, s) {
					t.Fatal(got, err)
				}
			})
		}
	}
}

func TestInvalidSettings(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"flows:\n  self:\n    enable: true\n", "line 3"},
		{"chatbox: {address: localhost:9000}", "numeric IP:port"},
		{"chatbox: {address: '127.0.0.1:0'}", "nonzero"},
		{"chatbox: {address: ''}", "numeric IP:port"},
		{"licenses_accepted: {license: yesterday}", "licenses_accepted"},
		{"flows: {}\n---\nflows: {}", "one YAML document"},
		{"flows: {self: {enabled: true, enabled: false}}", "already defined"},
		{"flows: {self: {spoken: auto}}", "flows.self.spoken"},
		{"flows: {world: {target: invalid}}", "flows.world.target"},
		{"chatbox: {template: '{{'}", "chatbox.template"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "-data-dir") {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSaveReplaceAndFailure(t *testing.T) {
	dir := t.TempDir()
	s := Defaults()
	s.Flows.Self.Enabled = true
	s.Chatbox.Address = "[::1]:9000"
	s.LicensesAccepted["example@revision"] = "2026-11-09T01:02:03Z"
	for range 2 {
		written, err := Save(dir, s)
		if err != nil {
			t.Fatal(err)
		}
		disk, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
		if err != nil || !bytes.Equal(disk, written) {
			t.Fatal("Save returned different bytes than settings.yaml", err)
		}
		got, err := Load(dir)
		if err != nil || !reflect.DeepEqual(got, s) {
			t.Fatalf("round trip: %+v, %v", got, err)
		}
	}
	bad := s
	bad.Chatbox.Address = "host:9"
	badLicense := Defaults()
	badLicense.LicensesAccepted["example@revision"] = "invalid"
	for _, invalid := range []Settings{bad, badLicense} {
		if _, err := Save(dir, invalid); !errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), filepath.Join(dir, "settings.yaml")) || strings.Contains(err.Error(), "-data-dir") {
			t.Fatalf("invalid save error = %v", err)
		}
	}
	got, err := Load(dir)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("failed save changed settings: %+v, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "settings.yaml" {
		t.Fatalf("temporary files: %v, %v", entries, err)
	}
}

func TestSaveRenameFailureCleansTemp(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "settings.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(dir, Defaults()); errcode.Of(err) != errcode.DiskWrite || errors.Is(err, ErrInvalidSettings) || !strings.Contains(err.Error(), dir) {
		t.Fatalf("got %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files: %v, %v", entries, err)
	}
}

func TestSettingsSymlinkEscape(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "settings.yaml")
	if err := os.WriteFile(target, []byte("chatbox: {address: '[::1]:9'}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "settings.yaml")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("read outside data directory")
	}
	if _, err := Save(dir, Defaults()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(target)
	if err != nil || string(b) != "chatbox: {address: '[::1]:9'}" {
		t.Fatalf("outside file changed: %q, %v", b, err)
	}
}

func TestSettingsErrorsKeepPathWithoutFlags(t *testing.T) {
	for _, cause := range []error{os.ErrPermission, syscall.EROFS} {
		err := settingsError("data", &os.PathError{Op: "open", Path: "settings.yaml", Err: cause})
		if !errors.Is(err, cause) || strings.Contains(err.Error(), "-data-dir") || !strings.Contains(err.Error(), "settings.yaml") {
			t.Fatalf("package error contains a flag or loses its path: %v", err)
		}
	}
}

func TestStreamingPreferences(t *testing.T) {
	dir := t.TempDir()
	s, err := Decode(dir, []byte("flows:\n  self:\n    enabled: true\n"))
	if err != nil || s.Flows.Self.Streaming || s.Flows.World.Streaming {
		t.Fatalf("existing settings: %+v, %v", s, err)
	}
	for _, flow := range []Flow{Self, World, ""} {
		s.Flows.Self.Streaming = flow == Self
		s.Flows.World.Streaming = flow == World
		b, err := Save(dir, s)
		if err != nil || (flow == "" && bytes.Contains(b, []byte("partials:"))) {
			t.Fatalf("save: %s, %v", b, err)
		}
		got, err := Load(dir)
		if err != nil || got.Flows != s.Flows {
			t.Fatalf("reload: %+v, %v", got.Flows, err)
		}
	}
}

func TestStreamingCompatibility(t *testing.T) {
	dir := t.TempDir()
	s, err := Decode(dir, []byte(`flows:
  self:
    partials: true
  world:
    partials: true
chatbox:
  reading_base_seconds: 3
  reading_factor: 1.5
`))
	if err != nil || !s.Flows.Self.Streaming || !s.Flows.World.Streaming {
		t.Fatal(s, err)
	}
	data, err := Save(dir, s)
	if err != nil || bytes.Count(data, []byte("partials: true")) != 2 || bytes.Contains(data, []byte("streaming:")) || !bytes.Contains(data, []byte("reading_base_seconds: 3")) || !bytes.Contains(data, []byte("reading_factor: 1.5")) {
		t.Fatalf("%s: %v", data, err)
	}
}
