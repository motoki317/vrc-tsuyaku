package chatbox

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

var longText = strings.Repeat("a", 145)
var fitCases = []struct {
	format, original, translation, want string
	trimmed                             bool
}{
	{DefaultTemplate, longText + "。", "ja", "[en] ja", true},
	{"{{.Original}}\n{{printf \"%.7s\" .Translation}}", longText + "。", "translation", "transla", true},
	{DefaultTemplate, "猫", "cat", "[ja] 猫\n[en] cat", false},
	{DefaultTemplate, longText + "、猫", "cat", "[ja] …猫\n[en] cat", true},
	{PlainTemplate, longText + "。", "cat", "cat", true},
	{TranslationTemplate, "", longText + " 3.5 miles", "…3.5 miles", true},
	{"{{.Original}} ({{.Translation}})", longText + "。", "cat", "(cat)", true},
	{"{{if .Original}}ja {{.Original}}\n{{.Translation}}{{end}}", longText + "。", "cat", "cat", true},
	{"{{len .Original}}: {{.Translation}}", longText, longText, "0: …" + longText[:140], true},
	{`{{printf "%.5s" .Original}}: {{.Translation}}`, longText, longText, ": …" + longText[:141], true},
	{longText, "", "", "…" + longText[:143], true},
	{strings.Repeat("a\n", 10) + "b", "", "", "…" + strings.Repeat("a\n", 8) + "b", true},
	{originalTemplate, strings.Repeat("😀", 73), "", "…" + strings.Repeat("😀", 71), true},
}

func TestFit(t *testing.T) {
	for _, c := range fitCases {
		got, trimmed, err := Fit(c.format, Message{c.original, c.translation, "ja", "en"})
		if err != nil || trimmed != c.trimmed || got != c.want {
			t.Errorf("%s: %q %v %v want %q", c.format, got, trimmed, err, c.want)
		}
	}
}

func FuzzFit(f *testing.F) {
	for _, c := range fitCases {
		f.Add(c.format, c.original, c.translation)
	}
	f.Fuzz(func(t *testing.T, format, a, b string) {
		s, _, err := Fit(format, Message{a, b, "ja", "en"})
		if err == nil && (!utf8.ValidString(s) || len(utf16.Encode([]rune(s))) > 144 || strings.Count(s, "\n") > 8) {
			t.Fatalf("invalid fit %q", s)
		}
	})
}
