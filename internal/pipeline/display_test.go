package pipeline

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
)

type displayRecord struct {
	pages []string
	times []time.Duration
	start time.Time
}

func (r *displayRecord) send(_ context.Context, page string) error {
	r.pages = append(r.pages, page)
	r.times = append(r.times, time.Since(r.start))
	return nil
}

func (r *displayRecord) check(t *testing.T, pages []string, times []time.Duration) {
	t.Helper()
	if !reflect.DeepEqual(r.pages, pages) || !reflect.DeepEqual(r.times, times) {
		t.Fatalf("writes = %q at %v, want %q at %v", r.pages, r.times, pages, times)
	}
}

func TestDisplayMergeAndChain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := displayRecord{start: time.Now()}
		d := display{send: r.send, emit: func(Event) {}}
		a, last := strings.Repeat("猫", 100), strings.Repeat("d", 100)
		for i, text := range []string{a, "hm", "c", last} {
			if i == 1 || i == 2 {
				time.Sleep(time.Second)
			}
			if err := d.show(t.Context(), 1, "{{.Original}}", defaultReadingTime, chatbox.Message{Original: text}); err != nil {
				t.Fatal(err)
			}
		}
		r.check(t, []string{a, a + " hm", a + " hm c", "…hm c " + last}, []time.Duration{0, time.Second, 2 * time.Second, 2 * time.Second})
	})
}

func TestDisplayDoesNotMerge(t *testing.T) {
	a := strings.Repeat("a", 100)
	for _, tc := range []struct {
		name, first, second, format string
		firstLang, secondLang       chatbox.Message
		idle                        time.Duration
	}{
		{name: "reading ended", first: a, second: "b", idle: 12 * time.Second},
		{name: "template differs", first: a, second: "b", format: "{{.Translation}}"},
		{name: "source differs", first: a, second: "b", firstLang: chatbox.Message{SourceLang: "ja"}, secondLang: chatbox.Message{SourceLang: "en"}},
		{name: "target differs", first: a, second: "b", firstLang: chatbox.Message{TargetLang: "ja"}, secondLang: chatbox.Message{TargetLang: "en"}},
		{name: "joined overflows", first: a, second: a},
		{name: "previous overflows", first: strings.Repeat("a", 145), second: "b"},
	} {
		for _, mode := range []string{"with Send", "without Send"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					r := displayRecord{start: time.Now()}
					log := eventLog{start: r.start}
					d := display{emit: log.emit}
					if mode == "with Send" {
						d.send = r.send
					}
					first, second := tc.firstLang, tc.secondLang
					first.Original = tc.first
					second.Original, second.Translation = tc.second, tc.second
					if err := d.show(t.Context(), 1, "{{.Original}}", defaultReadingTime, first); err != nil {
						t.Fatal(err)
					}
					time.Sleep(tc.idle)
					format := tc.format
					if format == "" {
						format = "{{.Original}}"
					}
					if err := d.show(t.Context(), 2, format, defaultReadingTime, second); err != nil {
						t.Fatal(err)
					}
					if merges := log.ofKind("merged"); len(merges) != 0 {
						t.Fatal(merges)
					}
					if d.send == nil {
						if time.Since(r.start) != tc.idle {
							t.Fatalf("flow without Send waited %s, want %s", time.Since(r.start), tc.idle)
						}
						return
					}
					want := tc.second
					if strings.Contains(tc.name, "overflows") {
						want = "…" + want
					}
					if got, at := r.pages[len(r.pages)-1], r.times[len(r.times)-1]; got != want || at != tc.idle {
						t.Fatalf("last page = %q at %s, want %q at %s", got, at, want, tc.idle)
					}
				})
			})
		}
	}
}

func TestDisplayFailedJoinedRender(t *testing.T) {
	for _, joined := range []string{`{{index .Translation 100}}`, " \t\n"} {
		t.Run(joined, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := displayRecord{start: time.Now()}
				d := display{send: r.send, emit: func(Event) {}}
				a := strings.Repeat("a", 100)
				format := `{{if gt (len .Original) 100}}` + joined + `{{else}}{{.Original}}{{end}}`
				for _, text := range []string{a, "b"} {
					if err := d.show(t.Context(), 1, format, defaultReadingTime, chatbox.Message{Original: text}); err != nil {
						t.Fatalf("joined render failure became a template error: %v", err)
					}
				}
				r.check(t, []string{a, "b"}, []time.Duration{0, 0})
			})
		})
	}
}

func TestDisplaySkippedPhrasePreservesMessage(t *testing.T) {
	for _, skipped := range []string{"bad", "blank"} {
		t.Run(skipped, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, last := strings.Repeat("a", 100), strings.Repeat("z", 100)
				originals := []string{a, skipped, "b", last}
				s := timedStages(originals, 0)
				s.Settings = func() PhraseSettings {
					return PhraseSettings{ReadingTime: defaultReadingTime, Template: `{{if eq .Original "bad"}}{{index .Translation 1000}}{{else if eq .Original "blank"}} {{else}}{{.Original}}{{end}}`}
				}
				r := displayRecord{start: time.Now()}
				s.Send = r.send
				log := eventLog{start: r.start}
				s.Emit = log.emit
				if err := Run(t.Context(), s); err != nil {
					t.Fatal(err)
				}
				r.check(t, []string{a, a + " b", "…b " + last}, []time.Duration{0, 0, 0})
				ids := log.ofKind("recognized")
				if len(ids) != len(originals) {
					t.Fatal(ids)
				}
				want := []string{"recognized", "translated", "sent"}
				if skipped == "bad" {
					want[2] = "error"
				}
				if kinds := log.phraseKinds(ids[1].PhraseID); !reflect.DeepEqual(kinds, want) {
					t.Fatalf("skipped phrase events = %v, want %v", kinds, want)
				}
			})
		})
	}
}

func TestDisplayStateEndsWithRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := displayRecord{start: time.Now()}
		for _, text := range []string{strings.Repeat("a", 100), "b"} {
			s := fakeStages()
			s.Source = fakeSource(1, nil)
			s.Settings = func() PhraseSettings {
				return PhraseSettings{ReadingTime: defaultReadingTime, Template: "{{.Translation}}"}
			}
			s.Translate = func(context.Context, string, PhraseSettings) (string, error) { return text, nil }
			s.Send = r.send
			if err := Run(t.Context(), s); err != nil {
				t.Fatal(err)
			}
		}
		r.check(t, []string{strings.Repeat("a", 100), "b"}, []time.Duration{0, 0})
	})
}

func TestDraftFallsBackWhenJoinFails(t *testing.T) {
	for _, format := range []string{`{{if eq .Original "a b"}}{{index .Original 99}}{{else}}{{.Translation}}{{end}}`, `{{if ne .Original "a b"}}{{.Translation}}{{end}}`} {
		synctest.Test(t, func(t *testing.T) {
			r := displayRecord{start: time.Now()}
			d := display{send: r.send, emit: func(Event) {}}
			if err := d.show(t.Context(), 1, format, defaultReadingTime, chatbox.Message{Original: "a", Translation: "first"}); err != nil {
				t.Fatal(err)
			}
			draft := revision{ctx: t.Context(), settings: PhraseSettings{Template: format}, event: Event{Original: "b", Text: "draft"}}
			d.tryPartial(draft, func(ctx context.Context, page string) (time.Time, error) { return time.Time{}, r.send(ctx, page) })
			r.check(t, []string{"first", "draft"}, []time.Duration{0, 0})
		})
	}
}

func TestDisplayWindows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := displayRecord{start: time.Now()}
		d := display{send: r.send, emit: func(Event) {}}
		settings := PhraseSettings{Template: chatbox.DefaultTemplate, ReadingTime: defaultReadingTime}
		draft := revision{ctx: t.Context(), settings: settings, event: Event{Original: "今日は", SourceLang: "ja", TargetLang: "en"}}
		for i, step := range []struct {
			second                      int
			original, translation, want string
		}{
			{0, "おはよう", "Good morning", "[ja] おはよう\n[en] Good morning"},
			{2, "", "", "[ja] おはよう 今日は\n[en] Good morning"},
			{4, "", "", "[ja] 今日は"},
			{5, "今日は", "Today", "[ja] 今日は\n[en] Today"},
			{7, "雨", "Rain", "[ja] 今日は 雨\n[en] Today Rain"},
			{9, "猫", "Cat", "[ja] 雨 猫\n[en] Rain Cat"},
		} {
			at := time.Duration(step.second) * time.Second
			time.Sleep(at - time.Since(r.start))
			if step.original == "" {
				d.tryPartial(draft, func(ctx context.Context, page string) (time.Time, error) { return time.Time{}, r.send(ctx, page) })
			} else if err := d.show(t.Context(), uint64(i+1), settings.Template, settings.ReadingTime, chatbox.Message{Original: step.original, Translation: step.translation, SourceLang: "ja", TargetLang: "en"}); err != nil {
				t.Fatal(err)
			}
			if len(r.pages) != i+1 || r.times[i] != at || r.pages[i] != step.want {
				t.Fatalf("at %v want %q got %q at %v", at, step.want, r.pages, r.times)
			}
		}
	})
}

func (d *display) show(ctx context.Context, id uint64, format string, reading chatbox.ReadingTime, m chatbox.Message) error {
	_, err := d.write(ctx, []result{{id: id, original: m.Original, translation: m.Translation, settings: PhraseSettings{SourceLang: m.SourceLang, TargetLang: m.TargetLang, Template: format, ReadingTime: reading}}})
	return err
}
