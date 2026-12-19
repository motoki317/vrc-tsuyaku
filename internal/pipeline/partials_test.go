package pipeline

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/glossary"
	"github.com/motoki317/vrc-tsuyaku/internal/vad"
)

func TestJapaneseDraftsLeaveFinalIntact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var final []float32
		for _, enabled := range []bool{false, true} {
			s := fakeStages()
			s.Partials = new(Partials)
			s.Partials.Configure(enabled)
			s.Probability = func(_ context.Context, x []float32) (float32, error) {
				if x[0] > 0 {
					return 1, nil
				}
				return 0, nil
			}
			settings := s.Settings()
			settings.Terms = []glossary.Term{{Source: "桔梗", Reading: "ききょう", Target: "Kikyo"}}
			s.Settings = func() PhraseSettings { return settings }
			var calls []int
			var drafts []string
			var translated []string
			s.Emit = func(e Event) {
				if e.Kind == KindPartial {
					if e.PhraseID != 0 || e.Text != "" || (e.Original != "" && e.SourceLang != "ja") {
						t.Errorf("unexpected partial: %+v", e)
					}
					drafts = append(drafts, e.Original)
				}
			}
			s.Recognize = func(_ context.Context, x []float32, ps PhraseSettings) (string, error) {
				if !slices.Equal(ps.Terms, settings.Terms) || x[4800] <= 0.001 {
					t.Error("missing hints or gain")
				}
				calls = append(calls, len(x))
				if x[len(x)-1] == 0 {
					if enabled && !slices.Equal(x, final) {
						t.Error("drafts changed final audio")
					}
					final = x
					return "ききょうです", nil
				}
				x[4800] = 1
				if len(calls) == 1 {
					return "ききょう", nil
				}
				return "ききょうで", nil
			}
			s.Translate = func(_ context.Context, text string, _ PhraseSettings) (string, error) {
				translated = append(translated, text)
				return "Kikyo", nil
			}
			s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
				step := func(voice, silence int) {
					samples := phraseAudio(voice*vad.WindowSamples, silence*vad.WindowSamples)
					for i := range samples {
						samples[i] *= 0.001
					}
					if err := consume(samples); err != nil {
						t.Error(err)
					}
					synctest.Wait()
				}
				step(0, 10)
				step(62, 0)
				if len(calls) != 0 {
					t.Error("pre-roll counted as speech")
				}
				step(1, 0)
				time.Sleep(2*time.Second - time.Nanosecond)
				step(62, 0)
				time.Sleep(time.Nanosecond)
				step(1, 0)
				time.Sleep(2 * time.Second)
				step(0, 16)
				return nil
			})
			if err := Run(t.Context(), s); err != nil {
				t.Fatal(err)
			}
			want := []int{4800 + 142*512}
			if enabled {
				want = append([]int{4800 + 63*512, 4800 + 126*512}, want...)
				if !slices.Equal(drafts, []string{"桔梗", "桔梗で", ""}) {
					t.Fatal(drafts)
				}
			} else if len(drafts) > 0 {
				t.Fatal(drafts)
			}
			if !slices.Equal(calls, want) || !slices.Equal(translated, []string{"桔梗です"}) {
				t.Fatalf("enabled=%v calls=%v translated=%v", enabled, calls, translated)
			}
		}
	})
}

func TestDraftCancellation(t *testing.T) {
	for _, reason := range []string{"disable", "endpoint", "cut", "stop"} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := fakeStages()
				s.Partials = new(Partials)
				s.Partials.Configure(true)
				var drafts []string
				s.Emit = func(e Event) {
					if e.Kind == KindPartial {
						drafts = append(drafts, e.Original)
					}
				}
				var calls []int
				release := make(chan struct{})
				s.Recognize = func(ctx context.Context, x []float32, _ PhraseSettings) (string, error) {
					calls = append(calls, len(x)/512)
					if len(calls) == 2 {
						<-release
						if ctx.Err() == nil {
							t.Error("draft not cancelled")
						}
						return "late", nil
					}
					return "今", nil
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
					step := func(voice, silence int) {
						if err := consume(phraseAudio(voice*512, silence*512)); err != nil {
							t.Error(err)
						}
						synctest.Wait()
					}
					step(63, 0)
					step(62, 0)
					time.Sleep(2 * time.Second)
					step(1, 0)
					time.Sleep(2 * time.Second)
					switch reason {
					case "disable":
						s.Partials.Configure(false)
						if !slices.Equal(drafts, []string{"今", ""}) {
							t.Error(drafts)
						}
						s.Partials.Configure(true)
						step(63, 0)
					case "endpoint":
						step(0, 16)
					case "cut":
						step(469-126, 0)
					case "stop":
						cancel()
						close(release)
						return ctx.Err()
					}
					close(release)
					synctest.Wait()
					if reason == "cut" {
						step(63, 0)
					}
					return nil
				})
				err := Run(ctx, s)
				if err != ctx.Err() {
					t.Fatal(err)
				}
				want := map[string][]int{"disable": {63, 126, 189}, "endpoint": {63, 126, 142}, "cut": {63, 126, 469, 63, 63}, "stop": {63, 126}}[reason]
				if !slices.Equal(calls, want) {
					t.Fatalf("calls %v want %v", calls, want)
				}
				expected := []string{"今", ""}
				if reason == "cut" {
					expected = append(expected, "今", "")
				}
				if !slices.Equal(drafts, expected) {
					t.Fatal(drafts)
				}
			})
		})
	}
}

func TestRestartKeepsDraftClockNotText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := fakeStages()
		s.Partials = new(Partials)
		var drafts []string
		s.Emit = func(e Event) {
			if e.Kind == KindPartial {
				drafts = append(drafts, e.Original)
			}
		}
		for run := range 2 {
			s.Partials.Configure(true)
			s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
				if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
					return err
				}
				synctest.Wait()
				if run == 1 {
					if !slices.Equal(drafts, []string{"text", ""}) {
						t.Error(drafts)
					}
					time.Sleep(2 * time.Second)
					if err := consume(phraseAudio(vad.WindowSamples, 0)); err != nil {
						return err
					}
					synctest.Wait()
				}
				return nil
			})
			if err := Run(t.Context(), s); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(drafts, []string{"text", "", "text", ""}) {
			t.Fatal(drafts)
		}
	})
}
