// Reimplements NeMo 2.7.3 greedy Token-and-Duration Transducer (TDT) decoding
// (Apache-2.0),
// https://github.com/NVIDIA/NeMo.
// Hints follow NeMo's GPU-accelerated phrase-boosting tree, as hints.go describes.
// Rollback of unfinished hints is VRC Tsuyaku's own addition.
// Judging a phrase by the mean log-probability of its tokens against a
// threshold follows avg_logprob and logprob_threshold of OpenAI Whisper (MIT),
// https://github.com/openai/whisper/blob/86098128c0b4f24f0e2aa2994de830614b474227/whisper/transcribe.py.
// No source code of either project is copied.
// See ../../THIRD_PARTY_NOTICES.md.

package asr

import (
	"context"
	"fmt"
	"math"
	"slices"
)

// Match NeMo's TDT cap so zero-duration predictions cannot hold a frame indefinitely.
const tdtMaxSymbolsPerFrame = 10

// tdtDurations counts the durations that a model scores, from 0 to 4 frames.
const tdtDurations = 5

const maxHintRollbacks = 8

// Models can emit low-confidence text for noise. Spoken fillers still count as
// speech, so apply the confidence cutoff without inspecting the transcript.
//
// The original sweep ran the previous Japanese model and int8 Parakeet v2 and v3
// on English audio, all on CPU. It used the pipeline's amplifyPhrase gain.
// Speech sets were audiobook clips cut at pauses, 60 synthetic chat sentences,
// and synthetic sentences with avatar names (120 Japanese, 60 English). The
// sweep ran the name sentences with and without the names as hints. The
// synthetic sentences used clean audio, white noise 15 dB below speech
// and an Opus round trip. Synthesized short answers used the clean and
// white-noise conditions. The sweep also included synthesized Japanese fillers.
// Other inputs were noise, hum, tones, buzz, clicks, bursts and audiobook clips
// low-passed at 350 Hz as a stand-in for humming.
//
// Each count uses transcripts below the cutoff out of all nonempty transcripts.
// The short-answer counts use only correct transcripts. Parakeet v2 still
// heard words in the low-passed clips, so those clips did not test v2 on humming.
// The sweep did not cover casual headset speech, human murmurs or v3 outside English.
func (v vocabulary) decodeConfident(tokens []int, confidence, threshold float64) (string, error) {
	if confidence < threshold {
		return "", nil
	}
	return v.decode(tokens)
}

// A decoder owns one phrase's prediction state. Scores computes candidate token
// and duration scores. Accept commits a token. A checkpoint restore replaces the state.
// The Scores slice remains valid until the next Scores or Accept call.
// While decoding, call Accept only for emitted nonblank tokens.
type tdtDecoder interface {
	Scores(frame int) ([]float32, error)
	Accept(token int) error
	// The restore function consumes its checkpoint and can run only once.
	checkpoint() (restore func() error, err error)
}

type tdtConfig struct {
	blank      int
	maxSymbols int
	hints      *compiledHints
}

type tdtProgress struct {
	frame, lastFrame, symbols int
	tokens                    []int
	logProbSum                float64
	scoredTokens              int
}

type hintCheckpoint struct {
	tdtProgress
	live    []hintMatch
	restore func() error
}

func greedyTDT(ctx context.Context, frames int, cfg tdtConfig, decoder tdtDecoder) ([]int, float64, error) {
	var hints *hintState
	if cfg.hints != nil {
		hints = newHintState(cfg.hints, cfg.blank)
	}
	p := tdtProgress{lastFrame: -1}
	var checkpoint *hintCheckpoint
	unbiasedNext := false
	rollbacks := 0
	rollback := func() error {
		if err := checkpoint.restore(); err != nil {
			return fmt.Errorf("restore decoder at frame %d: %w", checkpoint.frame, err)
		}
		unbiasedNext = true
		p = checkpoint.tdtProgress
		hints.live = append(hints.live[:0], checkpoint.live...)
		checkpoint = nil
		rollbacks++
		if rollbacks >= maxHintRollbacks {
			hints = nil
		}
		return nil
	}
	for p.frame < frames || checkpoint != nil {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if p.frame >= frames {
			if err := rollback(); err != nil {
				return nil, 0, err
			}
			continue
		}
		logits, err := decoder.Scores(p.frame)
		if err != nil {
			return nil, 0, fmt.Errorf("score frame %d: %w", p.frame, err)
		}
		if len(logits) != cfg.blank+1+tdtDurations {
			return nil, 0, fmt.Errorf("frame %d: unexpected logits length %d", p.frame, len(logits))
		}
		token, err := argmax(logits[:cfg.blank+1])
		if err != nil {
			return nil, 0, fmt.Errorf("frame %d tokens: %w", p.frame, err)
		}
		duration, err := argmax(logits[cfg.blank+1:])
		if err != nil {
			return nil, 0, fmt.Errorf("frame %d durations: %w", p.frame, err)
		}
		if token == cfg.blank && duration == 0 {
			duration = 1
		}
		unbiasedToken := token
		if hints != nil && !unbiasedNext && (token != cfg.blank || len(hints.live) > 0) {
			if token == cfg.blank {
				token = hints.continueOverBlank(logits[:cfg.blank+1], cfg.blank)
			} else {
				token = hints.choose(logits[:cfg.blank], token)
			}
			if token != unbiasedToken && checkpoint == nil {
				restore, err := decoder.checkpoint()
				if err != nil {
					return nil, 0, fmt.Errorf("checkpoint decoder at frame %d: %w", p.frame, err)
				}
				checkpoint = &hintCheckpoint{tdtProgress: p, live: slices.Clone(hints.live), restore: restore}
			}
		}
		unbiasedNext = false
		labelFrame := p.frame
		p.frame += duration
		if token == cfg.blank {
			continue
		}
		if hints != nil {
			completed, oldest := hints.accept(token, len(p.tokens))
			if checkpoint != nil {
				if completed >= 0 && completed <= len(checkpoint.tokens) {
					checkpoint = nil
				} else if oldest > len(checkpoint.tokens) {
					if err := rollback(); err != nil {
						return nil, 0, err
					}
					continue
				}
			}
		}
		p.tokens = append(p.tokens, token)
		if token == unbiasedToken {
			p.logProbSum += tokenLogProb(logits[:cfg.blank+1], token)
			p.scoredTokens++
		}
		if labelFrame == p.lastFrame {
			p.symbols++
		} else {
			p.lastFrame, p.symbols = labelFrame, 1
		}
		if err := decoder.Accept(token); err != nil {
			return nil, 0, fmt.Errorf("accept token %d at frame %d: %w", token, labelFrame, err)
		}
		if p.frame < frames && p.symbols >= cfg.maxSymbols && p.lastFrame == p.frame {
			p.frame++
		}
	}
	if p.scoredTokens == 0 {
		return p.tokens, 0, nil
	}
	return p.tokens, p.logProbSum / float64(p.scoredTokens), nil
}

func tokenLogProb(logits []float32, best int) float64 {
	// Subtract the winning score before exponentiating to keep the sum finite.
	maxLogit := float64(logits[best])
	var sum float64
	for _, logit := range logits {
		sum += math.Exp(float64(logit) - maxLogit)
	}
	return -math.Log(sum)
}

func argmax(values []float32) (int, error) {
	best := 0
	for i, value := range values {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0, fmt.Errorf("non-finite logit at index %d", i)
		}
		if value > values[best] {
			best = i
		}
	}
	return best, nil
}
