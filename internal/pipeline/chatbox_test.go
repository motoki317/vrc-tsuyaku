package pipeline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
	"github.com/motoki317/vrc-tsuyaku/internal/vad"
)

type fakeChatbox struct {
	start   time.Time
	times   []int64
	packets [][]byte
}

func (b *fakeChatbox) Write(packet []byte) (int, error) {
	b.times = append(b.times, time.Since(b.start).Milliseconds())
	b.packets = append(b.packets, packet)
	return len(packet), nil
}
func (*fakeChatbox) Close() error { return nil }

func (b *fakeChatbox) checkPages(t *testing.T, pages []string) {
	t.Helper()
	if len(b.packets) != len(pages) {
		t.Fatalf("packets %q, want %q", b.packets, pages)
	}
	for i, page := range pages {
		want := "/chatbox/input\x00\x00,sTF\x00\x00\x00\x00" + page + strings.Repeat("\x00", 4-len(page)%4)
		if string(b.packets[i]) != want {
			t.Errorf("packet %d = %q, want %q", i, b.packets[i], want)
		}
	}
}

func liveStages(b *fakeChatbox) Stages {
	s := fakeStages()
	s.Partials.Configure(true)
	q := chatbox.NewQueue(b)
	s.Send, s.TryPartial = q.Send, q.TryPartial
	s.WaitForToken = q.Wait
	return s
}

func TestChatboxBackToBack(t *testing.T) {
	for _, join := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			b := &fakeChatbox{start: time.Now()}
			s := liveStages(b)
			var log eventLog
			s.Emit = log.emit
			phrase := "A"
			s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
				if x[len(x)-1] != 0 {
					time.Sleep(60 * time.Millisecond)
					return phrase + " draft", nil
				}
				return phrase, nil
			}
			s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) {
				time.Sleep(550 * time.Millisecond)
				return "pair", nil
			}
			s.Translate = func(_ context.Context, text string, _ PhraseSettings) (string, error) {
				time.Sleep(888 * time.Millisecond)
				if text == "A" || join {
					return strings.Repeat(text, 60), nil
				}
				return strings.Repeat(text, 80), nil
			}
			s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
				for _, name := range []string{"A", "B"} {
					phrase = name
					time.Sleep(2 * time.Second)
					if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
						return err
					}
					time.Sleep(2512 * time.Millisecond)
					if err := consume(phraseAudio(0, 16*vad.WindowSamples)); err != nil {
						return err
					}
					synctest.Wait()
				}
				return nil
			})
			if err := Run(t.Context(), s); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(b.times, []int64{2060, 4060, 5400, 6572, 8572, 9912}) || !bytes.Contains(b.packets[0], []byte("A draft\x00")) || !bytes.Contains(b.packets[1], []byte("pair\x00")) {
				t.Fatalf("writes at %v: %q", b.times, b.packets)
			}
			if len(log.ofKind("sent")) != 2 || len(log.ofKind("page")) != 2 || (len(log.ofKind("merged")) == 1) != join {
				t.Fatal(log.entries)
			}
		})
	}
}

func TestChatboxFinalWinsDraftDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) {
			time.Sleep(time.Second)
			return "upgrade", nil
		}
		s.Translate = func(context.Context, string, PhraseSettings) (string, error) {
			time.Sleep(500 * time.Millisecond)
			return "final", nil
		}
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
				return err
			}
			time.Sleep(1500 * time.Millisecond)
			return consume(phraseAudio(0, 16*vad.WindowSamples))
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 2000}) || !bytes.Contains(b.packets[1], []byte("final")) {
			t.Fatal(b.times, b.packets)
		}
	})
}

func TestChatboxLatestAfterBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.Settings = func() PhraseSettings {
			return PhraseSettings{Template: "{{.Original}}", ReadingTime: chatbox.ReadingTime{Base: 2 * time.Second}}
		}
		var log eventLog
		s.Emit = log.emit
		release := make(chan struct{})
		s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
			switch phraseNumber(x) {
			case 1:
				<-release
				return strings.Repeat("a", 288), nil
			case 3:
				return "...", nil
			case 4:
				return "last", nil
			default:
				if x[len(x)-1] == 0 {
					return "", nil
				}
				if phraseNumber(x) == 63-phraseNumberWindowOffset {
					return "old", nil
				}
				return "latest", nil
			}
		}
		s.TranslatePartial = s.Translate
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			for i := 1; i <= 4; i++ {
				if err := consume(numberedPhrase(i, 16*vad.WindowSamples)); err != nil {
					return err
				}
				synctest.Wait()
			}
			close(release)
			synctest.Wait()
			for range 2 {
				if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
					return err
				}
				time.Sleep(2100 * time.Millisecond)
			}
			time.Sleep(2 * time.Second)
			return consume(phraseAudio(0, 16*vad.WindowSamples))
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 0, 0, 2100}) || !bytes.Contains(b.packets[3], []byte("latest")) || len(log.ofKind("skipped")) != 1 || len(log.ofKind("sent")) != 2 {
			t.Fatalf("writes at %v: %q, events %v", b.times, b.packets, log.entries)
		}
	})
}

func TestChatboxRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) {
			time.Sleep(100 * time.Millisecond)
			return "upgrade", nil
		}
		for run := range 2 {
			ctx, cancel := context.WithCancel(t.Context())
			s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
				if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
					return err
				}
				if run == 0 {
					time.Sleep(2100 * time.Millisecond)
				} else {
					time.Sleep(2000 * time.Millisecond)
				}
				cancel()
				return ctx.Err()
			})
			if err := Run(ctx, s); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
		if !slices.Equal(b.times, []int64{0, 2000, 4000}) || !bytes.Contains(b.packets[2], []byte("upgrade")) {
			t.Fatal(b.times, b.packets)
		}
	})
}

func TestChatboxReservationAcrossTranslationHandoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.Settings = func() PhraseSettings {
			return PhraseSettings{Template: chatbox.DefaultTemplate, ReadingTime: defaultReadingTime}
		}
		translated, release := make(chan struct{}), make(chan struct{})
		s.Emit = func(e Event) {
			if e.Kind == KindTranslated {
				close(translated)
				<-release
			}
		}
		s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
			if x[len(x)-1] != 0 {
				return "draft", nil
			}
			if phraseNumber(x) == 1 {
				return "first", nil
			}
			return "", nil
		}
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			if err := consume(numberedPhrase(1, 16*vad.WindowSamples)); err != nil {
				return err
			}
			<-translated
			if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
				return err
			}
			synctest.Wait()
			close(release)
			time.Sleep(1600 * time.Millisecond)
			return consume(phraseAudio(0, 16*vad.WindowSamples))
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 0}) || !bytes.Contains(b.packets[0], []byte("first")) || !bytes.Contains(b.packets[1], []byte("first draft")) {
			t.Fatal(b.times, b.packets)
		}
	})
}

func TestChatboxDraftTemplates(t *testing.T) {
	for _, tc := range []struct {
		name, format string
		pages        []string
		times        []int64
	}{
		{"coded", chatbox.DefaultTemplate, []string{"[ja] text", "[ja] text\n[en] translated text", "[ja] text\n[en] translated text"}, []int64{0, 2000, 2100}},
		{"plain", "{{.Original}}\n{{.Translation}}", []string{"text", "text\ntranslated text", "text\ntranslated text"}, []int64{0, 2000, 2100}},
		{"original", "{{.Original}}", []string{"text", "text"}, []int64{0, 2100}},
		{"translation", "{{.Translation}}", []string{"translated text", "translated text"}, []int64{100, 2100}},
		{"custom", "{{.Original}}:{{.Translation}}", []string{"text:translated text", "text:translated text"}, []int64{100, 2100}},
		{"empty", " ", nil, nil},
		{"invalid", "{{index .Translation 99}}", nil, nil},
		{"overlong", strings.Repeat("x", 145), []string{"…" + strings.Repeat("x", 143), "…" + strings.Repeat("x", 143)}, []int64{100, 2100}},
		{"world", chatbox.DefaultTemplate, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := &fakeChatbox{start: time.Now()}
				s := liveStages(b)
				if tc.name == "world" {
					s.Send = nil
				}
				settings := s.Settings()
				settings.Template, settings.ReadingTime = tc.format, chatbox.ReadingTime{}
				s.Settings = func() PhraseSettings { return settings }
				s.TranslatePartial = func(ctx context.Context, text string, ps PhraseSettings) (string, error) {
					time.Sleep(100 * time.Millisecond)
					return s.Translate(ctx, text, ps)
				}
				s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
					if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
						return err
					}
					time.Sleep(2100 * time.Millisecond)
					return consume(phraseAudio(0, 16*vad.WindowSamples))
				})
				if err := Run(t.Context(), s); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(b.times, tc.times) {
					t.Fatalf("writes at %v, want %v: %q", b.times, tc.times, b.packets)
				}
				b.checkPages(t, tc.pages)
			})
		})
	}
}

func TestChatboxRepeatsTranslationOnlyInNewPhrase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.Settings = func() PhraseSettings { return PhraseSettings{Template: "{{.Translation}}"} }
		s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
			if x[len(x)-1] == 0 {
				return "", nil
			}
			if len(x) < 100*vad.WindowSamples {
				return "one", nil
			}
			return "one two", nil
		}
		s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) { return "same", nil }
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			for range 2 {
				for range 2 {
					if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
						return err
					}
					time.Sleep(2 * time.Second)
				}
				if err := consume(phraseAudio(0, 16*vad.WindowSamples)); err != nil {
					return err
				}
				synctest.Wait()
			}
			return nil
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 4000}) {
			t.Fatal(b.times, b.packets)
		}
		b.checkPages(t, []string{"same", "same"})
	})
}

// Text that joins the phrases on both sides of a failed translation would hide the gap.
func TestChatboxDoesNotJoinAcrossFailedTranslation(t *testing.T) {
	for next, pages := range map[string][]string{
		"draft":         {"1=1", "1 2=1 2", "draft=4"},
		"waiting final": {"1 2=1 2", "4=4"},
	} {
		t.Run(next, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := &fakeChatbox{start: time.Now()}
				s := liveStages(b)
				s.Settings = func() PhraseSettings {
					return PhraseSettings{Template: "{{.Original}}={{.Translation}}", ReadingTime: chatbox.ReadingTime{Base: time.Minute}}
				}
				if next == "waiting final" {
					s.WaitForToken = func(context.Context) error { time.Sleep(2 * time.Second); return nil }
				}
				finals := 0
				s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
					if x[len(x)-1] != 0 {
						return "draft", nil
					}
					finals++
					return fmt.Sprint(finals), nil
				}
				s.Translate = func(_ context.Context, text string, _ PhraseSettings) (string, error) {
					if text == "3" {
						return "", errors.New("incomplete translation")
					}
					return text, nil
				}
				s.Source = sourceFunc(func(ctx context.Context, consume func([]float32) error) error {
					for range 3 {
						if err := consume(phraseAudio(8*vad.WindowSamples, 16*vad.WindowSamples)); err != nil {
							return err
						}
						synctest.Wait()
					}
					if next == "waiting final" {
						// The phrases before this one still wait for their first token.
						return consume(phraseAudio(8*vad.WindowSamples, 16*vad.WindowSamples))
					}
					time.Sleep(10 * time.Second)
					if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
						return err
					}
					time.Sleep(10 * time.Second)
					return errors.New("end before the final")
				})
				s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) { return "4", nil }
				_ = Run(t.Context(), s)
				b.checkPages(t, pages)
			})
		})
	}
}

func TestChatboxFoldWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		q := chatbox.NewQueue(b)
		defer q.Close()
		for range 5 {
			if err := q.Send(t.Context(), "burst"); err != nil {
				t.Fatal(err)
			}
		}
		s := timedStages([]string{"a", "b", "c"}, 300*time.Millisecond)
		s.Send = q.Send
		s.WaitForToken = q.Wait
		var log eventLog
		s.Emit = log.emit
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 0, 0, 0, 0, 1000}) || !bytes.Contains(b.packets[5], []byte("translated a translated b translated c")) || len(log.ofKind("sent")) != 3 || len(log.ofKind("page")) != 1 {
			t.Fatal(b.times, log.entries)
		}
	})
}

func TestChatboxSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.Chatbox = new(Chatbox)
		var log eventLog
		s.Emit = log.emit
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			for i := range 4 {
				if i == 1 {
					s.Chatbox.Set(false)
				}
				if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
					return err
				}
				synctest.Wait()
				if i == 2 {
					s.Chatbox.Set(true)
				}
				if err := consume(phraseAudio(0, 16*vad.WindowSamples)); err != nil {
					return err
				}
				synctest.Wait()
				time.Sleep(time.Second)
			}
			return nil
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if len(log.ofKind("translated")) != 4 || len(log.ofKind("unsent")) != 2 || len(log.ofKind("sent")) != 2 || len(log.ofKind("merged")) != 0 {
			t.Fatal(log.entries)
		}
		for i, packet := range b.packets {
			if b.times[i] == 1000 || b.times[i] == 2000 || bytes.Contains(packet, []byte("text text")) {
				t.Fatalf("unexpected packet %q at %v", packet, b.times)
			}
		}
	})
}

func TestChatboxOffDuringWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := timedStages([]string{"one", "two"}, 0)
		s.Chatbox = new(Chatbox)
		var log eventLog
		s.Emit = log.emit
		r := displayRecord{}
		s.Send = r.send
		s.WaitForToken = func(context.Context) error { s.Chatbox.Set(false); s.Chatbox.Set(true); return nil }
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if len(r.pages) != 0 || len(log.ofKind("unsent")) != 2 {
			t.Fatal(r.pages, log.entries)
		}
	})
}

func TestChatboxOffWhileSendWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		q := chatbox.NewQueue(b)
		defer q.Close()
		for range 5 {
			if err := q.Send(t.Context(), "burst"); err != nil {
				t.Fatal(err)
			}
		}
		s := timedStages([]string{"private"}, 0)
		s.Chatbox = new(Chatbox)
		s.Send = q.Send
		var log eventLog
		s.Emit = log.emit
		done := make(chan error, 1)
		go func() { done <- Run(t.Context(), s) }()
		synctest.Wait()
		s.Chatbox.Set(false)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if len(b.packets) != 5 || len(log.ofKind("unsent")) != 1 || time.Since(b.start) != 0 {
			t.Fatal(b.times, log.entries)
		}
	})
}
