// Reimplements NeMo 2.7.3 zero-padding of clips under one second to one second,
// split across both sides with any extra sample on the right (Apache-2.0):
// https://github.com/NVIDIA/NeMo, TranscriptionTensorDataset._pad_audio in
// nemo/collections/asr/parts/mixins/transcription.py.
// Reimplements Haas-ASR offline ONNX decoding (Apache-2.0),
// https://github.com/third-intelligence/Haas-ASR/tree/b4c7a4f/ondevice/onnx.
// See ../../THIRD_PARTY_NOTICES.md.

package asr

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sync"

	ort "github.com/getcharzp/onnxruntime_purego"
	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
)

const (
	haasBlank = 3072

	// Match NeMo's transcribe(), which pads clips shorter than one second with zeros on both sides.
	haasMinAudioSamples = 16000

	haasWidth = 640

	// On 600 FLEURS, ReazonSpeech and SpeechBSD clips, -0.3 dropped two
	// transcripts. -0.4 kept both and rejected all 11 tone-burst transcripts.
	haasMinConfidence = -0.4
)

type Haas struct {
	hints                *hintVocabulary
	mu                   sync.RWMutex
	engine               *Engine
	vocab                vocabulary
	mel                  *melFrontend
	encoder, step, joint *ort.Session
}

func newHaas(engine *Engine, files catalog.HaasFiles) (*Haas, error) {
	b, err := os.ReadFile(files.Vocabulary)
	if err != nil {
		return nil, err
	}
	var vocab vocabulary
	if err = json.Unmarshal(b, &vocab); err != nil {
		return nil, err
	}
	if len(vocab) != haasBlank {
		return nil, fmt.Errorf("Haas vocabulary has %d pieces, want %d", len(vocab), haasBlank)
	}
	mel, err := loadMel(files)
	if err != nil {
		return nil, err
	}
	h := &Haas{mel: mel, engine: engine, vocab: vocab, hints: newHintVocabulary(vocab, false)}
	for _, spec := range []struct {
		name, path string
		threads    int
		session    **ort.Session
	}{
		{"encoder", files.Encoder, encoderThreads, &h.encoder},
		{"prediction", files.Decoder, 1, &h.step},
		{"joint", files.Joint, 1, &h.joint},
	} {
		*spec.session, err = engine.session(spec.path, spec.threads)
		if err != nil {
			h.close()
			return nil, fmt.Errorf("load Haas %s: %w", spec.name, err)
		}
	}
	return h, nil
}

func (h *Haas) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, session := range []*ort.Session{h.encoder, h.step, h.joint} {
		if session != nil {
			session.Close()
		}
	}
	h.encoder, h.step, h.joint = nil, nil, nil
}

// Transcribe follows the audio, concurrency and cancellation contract of [Recognizer].
func (h *Haas) Transcribe(ctx context.Context, audio []float32, words []string) (string, error) {
	tokens, confidence, err := h.tokens(ctx, audio, words)
	if err != nil {
		return "", err
	}
	return h.vocab.decodeConfident(tokens, confidence, haasMinConfidence)
}

func (h *Haas) tokens(ctx context.Context, audio []float32, words []string) ([]int, float64, error) {
	h.engine.mu.RLock()
	defer h.engine.mu.RUnlock()
	h.mu.RLock()
	defer h.mu.RUnlock()
	if err := h.engine.checkAudio(ctx, audio); err != nil {
		return nil, 0, err
	}
	if h.encoder == nil {
		return nil, 0, fmt.Errorf("Haas model is released")
	}
	encoded, err := h.encode(ctx, audio)
	if err != nil {
		return nil, 0, err
	}
	d, err := h.decoder(encoded)
	if err != nil {
		return nil, 0, err
	}
	defer d.close()
	return greedyTDT(ctx, len(encoded)/haasWidth, tdtConfig{
		blank: haasBlank, maxSymbols: tdtMaxSymbolsPerFrame, hints: h.hints.compile(words),
	}, d)
}

func padAudio(audio []float32) []float32 {
	if len(audio) >= haasMinAudioSamples {
		return audio
	}
	padded := make([]float32, haasMinAudioSamples)
	copy(padded[(haasMinAudioSamples-len(audio))/2:], audio)
	return padded
}

func (h *Haas) encode(ctx context.Context, audio []float32) ([]float32, error) {
	mel := h.mel.features(padAudio(audio))
	input, err := ort.NewTensor([]int64{1, melBands, int64(len(mel) / melBands)}, mel)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	speaker, err := ort.NewTensor([]int64{1, 192}, make([]float32, 192))
	if err != nil {
		return nil, err
	}
	defer speaker.Close()
	weight, err := ort.NewTensor([]int64{1}, []float32{0})
	if err != nil {
		return nil, err
	}
	defer weight.Close()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out, err := h.encoder.Run(map[string]*ort.Value{"mel": input, "speaker_embedding": speaker, "speaker_weight": weight})
	if err != nil {
		return nil, fmt.Errorf("Haas encoder: %w", err)
	}
	defer closeValues(out)
	data, shape, err := tensorData[float32](out, "encoded_projected", []int64{1, -1, haasWidth})
	if err != nil {
		return nil, err
	}
	n, _, err := tensorData[int32](out, "encoded_length", []int64{1})
	if err != nil {
		return nil, err
	}
	if n[0] < 0 || int64(n[0]) > shape[1] {
		return nil, fmt.Errorf("invalid Haas encoder length %d", n[0])
	}
	return slices.Clone(data[:int(n[0])*haasWidth]), nil
}

type haasDecoder struct {
	h       *Haas
	encoded []float32
	state   map[string]*ort.Value
	pending int
}

func (h *Haas) decoder(encoded []float32) (*haasDecoder, error) {
	const size = 48640
	state, err := ort.NewTensor([]int64{1, size}, make([]float32, size))
	if err != nil {
		return nil, err
	}
	return &haasDecoder{h: h, encoded: encoded, state: map[string]*ort.Value{"next_decoder_state": state}, pending: haasBlank}, nil
}

func (d *haasDecoder) close() { closeValues(d.state) }

func (d *haasDecoder) checkpoint() (func() error, error) {
	state, err := snapshotFloats(d.state, "next_decoder_state", "decoder_projected")
	if err != nil {
		return nil, err
	}
	return func() error {
		restored, err := restoreFloats(state)
		if err != nil {
			return err
		}
		d.close()
		d.state = restored
		d.pending = -1
		return nil
	}, nil
}

// The prediction graph also scores the next frame, which is not known until Scores.
func (d *haasDecoder) Accept(token int) error { d.pending = token; return nil }

func (d *haasDecoder) Scores(frame int) ([]float32, error) {
	x, err := ort.NewTensor([]int64{1, haasWidth}, d.encoded[frame*haasWidth:(frame+1)*haasWidth])
	if err != nil {
		return nil, err
	}
	defer x.Close()
	if d.pending < 0 {
		out, err := d.h.joint.Run(map[string]*ort.Value{"encoded_projected": x, "decoder_projected": d.state["decoder_projected"]})
		if err != nil {
			return nil, err
		}
		defer closeValues(out)
		return haasScores(out)
	}
	label, err := ort.NewTensor([]int64{1}, []int32{int32(d.pending)})
	if err != nil {
		return nil, err
	}
	defer label.Close()
	const intended = 1
	mode, err := ort.NewTensor([]int64{1}, []int32{intended})
	if err != nil {
		return nil, err
	}
	defer mode.Close()
	out, err := d.h.step.Run(map[string]*ort.Value{"label": label, "decoder_state": d.state["next_decoder_state"], "encoded_projected": x, "mode": mode})
	if err != nil {
		return nil, err
	}
	d.close()
	d.state = out
	d.pending = -1
	return haasScores(out)
}

func haasScores(out map[string]*ort.Value) ([]float32, error) {
	logits, _, err := tensorData[float32](out, "label_logits", []int64{1, haasBlank + 1})
	if err != nil {
		return nil, err
	}
	dur, _, err := tensorData[int32](out, "duration", []int64{1})
	if err != nil {
		return nil, err
	}
	// Haas returns the winning duration, not its scores. Preserve the label logits for hints and confidence.
	var scores [tdtDurations]float32
	if dur[0] < 0 || int(dur[0]) >= len(scores) {
		return nil, fmt.Errorf("invalid Haas duration %d", dur[0])
	}
	scores[dur[0]] = 1
	return append(logits[:len(logits):len(logits)], scores[:]...), nil
}
