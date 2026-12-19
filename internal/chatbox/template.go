// The default template follows the defaults from VRCT (MIT):
// SEND_MESSAGE_FORMAT_PARTS.translation_first: False (original before translation)
// and its top-level separator: "\n".
// No upstream source code is copied.
// https://github.com/misyaguziya/VRCT/blob/9427520c0ae39406a17ba0f280b1ad2735395d51/src-python/controller.py
// https://github.com/misyaguziya/VRCT/blob/9427520c0ae39406a17ba0f280b1ad2735395d51/src-python/config.py
// See ../../THIRD_PARTY_NOTICES.md.

package chatbox

import (
	"errors"
	"fmt"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

const (
	originalTemplate    = "{{.Original}}"
	TranslationTemplate = "{{.Translation}}"
	PlainTemplate       = originalTemplate + "\n" + TranslationTemplate
	codedOriginal       = "[{{.SourceLang}}] " + originalTemplate
	DefaultTemplate     = codedOriginal + "\n[{{.TargetLang}}] " + TranslationTemplate
)

// ErrTemplate distinguishes a phrase's formatting failure from a failed UDP send.
var ErrTemplate = errcode.With(errcode.Template, errors.New("chatbox template"))

const (
	MinReadingBaseSeconds     = 1.0
	MaxReadingBaseSeconds     = 10.0
	DefaultReadingBaseSeconds = 2.0
	MinReadingFactor          = 1.0
	MaxReadingFactor          = 8.0
	DefaultReadingFactor      = 2.0
)

// ReadingTime gives viewers a fixed time to notice the chatbox. The factor
// adds a margin over the time it takes to read the message aloud.
type ReadingTime struct {
	Base   time.Duration
	Factor float64
}

func NewReadingTime(baseSeconds, factor float64) ReadingTime {
	return ReadingTime{Base: time.Duration(baseSeconds * float64(time.Second)), Factor: factor}
}

func (r ReadingTime) duration(aloud time.Duration) time.Duration {
	return r.Base + time.Duration(r.Factor*float64(aloud))
}

func (r ReadingTime) Duration(m Message) time.Duration {
	return r.duration(SlowerReading(m).duration())
}

// Six seconds of speech is about 35 Japanese characters.
const backlogReadAloudTime = 6 * time.Second

// BacklogBound limits how long a waiting page can fall behind its translation.
func (r ReadingTime) BacklogBound() time.Duration {
	return r.duration(backlogReadAloudTime)
}

type Message struct {
	Original    string `json:"original"`
	Translation string `json:"translation"`
	SourceLang  string `json:"sourceLang"`
	TargetLang  string `json:"targetLang"`
}

// Reading keeps the count and rate together so the preview can show the calculation.
type Reading struct {
	Characters   int
	PerCharacter time.Duration
}

func (r Reading) duration() time.Duration {
	return time.Duration(r.Characters) * r.PerCharacter
}

// SlowerReading uses the side that takes longer to read aloud, even when the
// template hides that side. The original wins a tie.
func SlowerReading(m Message) Reading {
	original := Reading{utf8.RuneCountInString(m.Original), catalog.ReadAloudRate(m.SourceLang)}
	translation := Reading{utf8.RuneCountInString(m.Translation), catalog.ReadAloudRate(m.TargetLang)}
	if translation.duration() > original.duration() {
		return translation
	}
	return original
}

// Join separates nonempty originals and translations with one space and keeps m's languages.
func (m Message) Join(next Message) Message {
	join := func(a, b string) string {
		if a == "" {
			return b
		}
		if b == "" {
			return a
		}
		return a + " " + b
	}
	m.Original = join(m.Original, next.Original)
	m.Translation = join(m.Translation, next.Translation)
	return m
}

func parseTemplate(format string) (*template.Template, error) {
	t, err := template.New("chatbox").Option("missingkey=error").Parse(format)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTemplate, err)
	}
	return t, nil
}

// ValidateTemplate executes a sample because parsing alone accepts field typos.
func ValidateTemplate(format string) error {
	_, _, err := Fit(format, Message{
		Original: "original", Translation: "translation",
		SourceLang: "source", TargetLang: "target",
	})
	return err
}

func execute(t *template.Template, message Message) (string, error) {
	var rendered strings.Builder
	if err := t.Execute(&rendered, message); err != nil {
		return "", fmt.Errorf("%w: %w", ErrTemplate, err)
	}
	text := rendered.String()
	if !utf8.ValidString(text) {
		return "", fmt.Errorf("%w: text must be valid UTF-8", ErrTemplate)
	}
	if strings.ContainsRune(text, 0) {
		return "", fmt.Errorf("%w: text must not contain NUL", ErrTemplate)
	}
	return strings.TrimSpace(text), nil
}

func RenderPartial(format string, m Message) string {
	if m.Translation == "" {
		switch format {
		case DefaultTemplate:
			format = codedOriginal
		case PlainTemplate, originalTemplate:
			format = originalTemplate
		default:
			return ""
		}
	}
	text, _, err := Fit(format, m)
	if err != nil {
		return ""
	}
	return text
}
