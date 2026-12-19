package chatbox

import (
	"strings"
	"text/template"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// https://docs.vrchat.com/docs/osc-as-input-controller
// Assume Unity counts UTF-16 units. Only explicit line breaks are predictable.
const maxLines = 9
const maxUnits = 144

func tail(s string) string {
	units, lines := 0, 1
	for i := len(s); i > 0; {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		units += utf16.RuneLen(r)
		if r == '\n' {
			lines++
		}
		if units >= maxUnits || lines > maxLines {
			return s[i:]
		}
		i -= n
	}
	return s
}

func fits(s string) bool {
	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
		if units > maxUnits {
			return false
		}
	}
	return strings.Count(s, "\n") < maxLines
}

func Fit(format string, m Message) (string, bool, error) {
	t, err := parseTemplate(format)
	if err != nil {
		return "", false, err
	}
	full, err := execute(t, m)
	if err != nil || fits(full) {
		return full, false, err
	}
	if text := suffix(m.Original, m.Translation == "", func(s string) (string, error) { m.Original = s; return execute(t, m) }); text != "" {
		return text, true, nil
	}
	if m.Translation != "" {
		render := func(s string) (string, error) { m.Translation = s; return withoutOriginal(t, m, full) }
		text, err := render(m.Translation)
		if err == nil && text != "" {
			if fits(text) {
				return text, true, nil
			}
			if short := suffix(m.Translation, true, render); short != "" {
				return short, true, nil
			}
			full = text
		}
	}
	return "…" + tail(full), true, nil
}

func suffix(s string, fallback bool, render func(string) (string, error)) string {
	end := tail(s)
	start := len(s) - len(end)
	try := func(i int) string {
		if i <= 0 || i >= len(s) {
			return ""
		}
		text, err := render("…" + s[i:])
		if err == nil && fits(text) {
			return text
		}
		return ""
	}
	boundary := false
	for i, r := range s {
		if unicode.IsSpace(r) || strings.ContainsRune("、。，．！？", r) {
			boundary = true
			j := i + utf8.RuneLen(r)
			if j >= start && j < len(s) {
				next, _ := utf8.DecodeRuneInString(s[j:])
				if !unicode.IsSpace(next) {
					if text := try(j); text != "" {
						return text
					}
				}
			}
		}
	}
	if !boundary || fallback {
		for i := range end {
			if text := try(start + i); text != "" {
				return text
			}
		}
	}
	return ""
}

func withoutOriginal(t *template.Template, m Message, full string) (string, error) {
	original, translation := "\ue000orig\ue000", "\ue001trans\ue001"
	empty := func() (string, error) { m.Original = ""; return execute(t, m) }
	if strings.Contains(full, original) || strings.Contains(full, translation) {
		return empty()
	}
	probe := m
	probe.Original = original
	probe.Translation = translation
	text, err := execute(t, probe)
	if err != nil || !strings.Contains(text, original) || !strings.Contains(text, translation) {
		return empty()
	}
	probe.Translation = m.Translation
	actual, err := execute(t, probe)
	if err != nil || actual != strings.TrimSpace(strings.ReplaceAll(text, translation, m.Translation)) {
		return empty()
	}
	lines := strings.Split(text, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if strings.Contains(line, original) && !strings.Contains(line, translation) {
			continue
		}
		kept = append(kept, strings.ReplaceAll(line, original, ""))
	}
	return strings.TrimSpace(strings.ReplaceAll(strings.Join(kept, "\n"), translation, m.Translation)), nil
}
