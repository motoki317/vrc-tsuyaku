// Reimplements the combined prediction/joint step in onnx-asr 0.12.0 (MIT),
// https://github.com/istupakov/onnx-asr, models/nemo.py.
// No upstream source code is copied.
// See ../../THIRD_PARTY_NOTICES.md.

package asr

import (
	"context"
	"fmt"
	"os"
	"sync"

	ort "github.com/getcharzp/onnxruntime_purego"
	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
)

// At -0.7, v2 rejects 41 of 72 noise transcripts and v3 rejects 9 of 43.
// V2 drops 0 of 149 correctly recognized short answers and v3 drops 0 of 150.
// At -0.3, v2 would drop 16 of 149 short answers and v3 would drop 12 of 150.
// At -0.6, v3 would reject 23 of 43 noise transcripts and keep all correctly
// recognized speech, but v2's "No." at -0.66 would fall below the cutoff.
//
// For noise, v2 scores "Mm-hmm." at -0.35 to -0.08. Any cutoff that keeps
// its lowest-scoring "Yes." at -0.45 also keeps those noise transcripts.
//
// Each count is transcripts below the cutoff out of all nonempty transcripts.
// Short-answer counts use only correct transcripts. The sweep ran on the CPU with
// English audio and amplifyPhrase gain: audiobook clips cut at pauses, 60 synthetic
// chat sentences and 60 with avatar names (with and without hints). The synthetic sentences
// were clean, with white noise 15 dB below speech, or after an Opus round trip. Synthesized short
// answers were clean or with the same noise. Noise inputs were noise, hum, tones,
// buzz, clicks, bursts and audiobook clips low-passed at 350 Hz. v2 still heard
// words in the low-passed clips. Casual headset speech, human murmurs and v3
// outside English are not covered.
const parakeetMinConfidence = -0.7

// Parakeet recognizes speech with the int8 Parakeet TDT 0.6B v2 or v3 networks.
type Parakeet struct {
	mu                              sync.RWMutex
	engine                          *Engine
	vocab                           vocabulary
	hints                           *hintVocabulary
	blank                           int
	features, encoder, decoderJoint *ort.Session
}

func newParakeet(engine *Engine, files catalog.ParakeetFiles) (*Parakeet, error) {
	f, err := os.Open(files.Vocabulary)
	if err != nil {
		return nil, fmt.Errorf("open vocabulary: %w", err)
	}
	vocab, err := readVocabulary(f)
	f.Close()
	if err != nil {
		return nil, err
	}
	if (len(vocab) != 1025 && len(vocab) != 8193) || vocab[len(vocab)-1] != "<blk>" {
		return nil, fmt.Errorf("Parakeet vocabulary must have 1025 (v2) or 8193 (v3) entries ending with <blk>")
	}
	p := &Parakeet{engine: engine, vocab: vocab, blank: len(vocab) - 1, hints: newHintVocabulary(vocab, true)}
	for _, spec := range []struct {
		name, path string
		threads    int
		session    **ort.Session
	}{
		{"features", files.Features, 1, &p.features},
		{"encoder", files.Encoder, encoderThreads, &p.encoder},
		{"decoder/joint", files.DecoderJoint, 1, &p.decoderJoint},
	} {
		*spec.session, err = engine.session(spec.path, spec.threads)
		if err != nil {
			p.close()
			return nil, fmt.Errorf("load Parakeet %s: %w", spec.name, err)
		}
	}
	return p, nil
}

func (p *Parakeet) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, session := range []*ort.Session{p.features, p.encoder, p.decoderJoint} {
		if session != nil {
			session.Close()
		}
	}
	p.features, p.encoder, p.decoderJoint = nil, nil, nil
}

// Transcribe follows the audio, concurrency and cancellation contract of [Recognizer].
func (p *Parakeet) Transcribe(ctx context.Context, audio []float32, words []string) (string, error) {
	tokens, confidence, err := p.tokens(ctx, audio, words)
	if err != nil {
		return "", err
	}
	return p.vocab.decodeConfident(tokens, confidence, parakeetMinConfidence)
}

func (p *Parakeet) tokens(ctx context.Context, audio []float32, words []string) ([]int, float64, error) {
	p.engine.mu.RLock()
	defer p.engine.mu.RUnlock()
	p.mu.RLock()
	defer p.mu.RUnlock()
	if err := p.engine.checkAudio(ctx, audio); err != nil {
		return nil, 0, err
	}
	if p.encoder == nil {
		return nil, 0, fmt.Errorf("Parakeet model is released")
	}
	encoded, err := p.encode(ctx, audio)
	if err != nil {
		return nil, 0, err
	}
	d, err := p.decoder(encoded)
	if err != nil {
		return nil, 0, err
	}
	defer d.close()
	return greedyTDT(ctx, len(encoded)/1024, tdtConfig{
		blank: p.blank, maxSymbols: tdtMaxSymbolsPerFrame, hints: p.hints.compile(words),
	}, d)
}

func (p *Parakeet) encode(ctx context.Context, audio []float32) ([]float32, error) {
	x, err := ort.NewTensor([]int64{1, int64(len(audio))}, audio)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	length, err := ort.NewTensor([]int64{1}, []int64{int64(len(audio))})
	if err != nil {
		return nil, err
	}
	defer length.Close()
	features, err := p.features.Run(map[string]*ort.Value{"waveforms": x, "waveforms_lens": length})
	if err != nil {
		return nil, fmt.Errorf("Parakeet features: %w", err)
	}
	defer closeValues(features)
	if _, _, err := tensorData[float32](features, "features", []int64{1, 128, -1}); err != nil {
		return nil, err
	}
	if _, _, err := tensorData[int64](features, "features_lens", []int64{1}); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	encoded, err := p.encoder.Run(map[string]*ort.Value{"audio_signal": features["features"], "length": features["features_lens"]})
	if err != nil {
		return nil, fmt.Errorf("Parakeet encoder: %w", err)
	}
	defer closeValues(encoded)
	return encoderFrames(encoded)
}

type parakeetDecoder struct {
	p           *Parakeet
	encoded     []float32
	last        int32
	state, next map[string]*ort.Value
}

func (p *Parakeet) decoder(encoded []float32) (*parakeetDecoder, error) {
	d := &parakeetDecoder{p: p, encoded: encoded, last: int32(p.blank), state: make(map[string]*ort.Value)}
	for _, name := range []string{"output_states_1", "output_states_2"} {
		value, err := ort.NewTensor([]int64{2, 1, 640}, make([]float32, 2*640))
		if err != nil {
			d.close()
			return nil, err
		}
		d.state[name] = value
	}
	return d, nil
}

func (d *parakeetDecoder) close() {
	closeValues(d.state)
	closeValues(d.next)
}

func (d *parakeetDecoder) checkpoint() (func() error, error) {
	state, err := snapshotFloats(d.state, "output_states_1", "output_states_2")
	if err != nil {
		return nil, err
	}
	last := d.last
	return func() error {
		restored, err := restoreFloats(state)
		if err != nil {
			return err
		}
		closeValues(d.state)
		closeValues(d.next)
		d.state, d.next, d.last = restored, nil, last
		return nil
	}, nil
}

func (d *parakeetDecoder) Scores(frame int) ([]float32, error) {
	// A blank makes greedyTDT skip Accept. Discard the uncommitted candidate
	// from the previous Scores call before computing one from the last token.
	closeValues(d.next)
	d.next = nil
	x, err := ort.NewTensor([]int64{1, 1024, 1}, d.encoded[frame*1024:(frame+1)*1024])
	if err != nil {
		return nil, err
	}
	defer x.Close()
	target, err := ort.NewTensor([]int64{1, 1}, []int32{d.last})
	if err != nil {
		return nil, err
	}
	defer target.Close()
	length, err := ort.NewTensor([]int64{1}, []int32{1})
	if err != nil {
		return nil, err
	}
	defer length.Close()
	d.next, err = d.p.decoderJoint.Run(map[string]*ort.Value{
		"encoder_outputs": x, "targets": target, "target_length": length,
		"input_states_1": d.state["output_states_1"], "input_states_2": d.state["output_states_2"],
	})
	if err != nil {
		return nil, fmt.Errorf("Parakeet decoder/joint: %w", err)
	}
	for _, name := range []string{"output_states_1", "output_states_2"} {
		if _, _, err := tensorData[float32](d.next, name, []int64{2, 1, 640}); err != nil {
			return nil, err
		}
	}
	logits, _, err := tensorData[float32](d.next, "outputs", []int64{1, 1, 1, int64(d.p.blank + 1 + tdtDurations)})
	return logits, err
}

// Accept requires a successful Scores call to supply the next prediction state.
func (d *parakeetDecoder) Accept(token int) error {
	closeValues(d.state)
	d.state, d.next = d.next, nil
	d.last = int32(token)
	return nil
}
