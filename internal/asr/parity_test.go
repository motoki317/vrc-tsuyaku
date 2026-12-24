package asr

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
)

type reference struct {
	ID     string `json:"id"`
	Hyp    string `json:"hyp"`
	Lang   string `json:"lang"`
	Tokens []int  `json:"tokens"`
}

func requireEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Skipf("set %s to run this gated test", name)
	}
	return value
}

func readReferences(t *testing.T, env string) []reference {
	t.Helper()
	f, err := os.Open(requireEnv(t, env))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []reference
	for d := json.NewDecoder(f); ; {
		var row reference
		if err := d.Decode(&row); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		t.Fatal("reference contains no clips")
	}
	return rows
}

func readTestWAV(t *testing.T, dir, id string) []float32 {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, id+".wav"))
	if err != nil {
		t.Fatal(err)
	}
	// The parity fixture uses canonical PCM16 WAVs with a 44-byte header.
	if len(data) < 44 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WAVEfmt " ||
		binary.LittleEndian.Uint32(data[16:20]) != 16 || binary.LittleEndian.Uint16(data[20:22]) != 1 ||
		binary.LittleEndian.Uint16(data[22:24]) != 1 || binary.LittleEndian.Uint32(data[24:28]) != 16000 ||
		binary.LittleEndian.Uint16(data[34:36]) != 16 || string(data[36:40]) != "data" ||
		int(binary.LittleEndian.Uint32(data[40:44])) != len(data)-44 || (len(data)-44)%2 != 0 {
		t.Fatalf("%s: expected canonical mono 16 kHz PCM16 WAV", id)
	}
	audio := make([]float32, (len(data)-44)/2)
	for i := range audio {
		audio[i] = float32(int16(binary.LittleEndian.Uint16(data[44+2*i:]))) / 32768
	}
	return audio
}

func loadTestHaas(t *testing.T, e *Engine, bundle string) *Haas {
	t.Helper()
	h, release, err := e.LoadHaas(catalog.HaasBundle(bundle))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return h
}

// TestHaasCPUParity compares canonical mono PCM16 WAVs against Haas-ASR b4c7a4f,
// ONNX decoder, intended mode, with padAudio applied before MelFrontend.
// For exact int8 parity use float64 FFT, log and normalization, with float32
// power and sequential filter sums. NumPy defaults can change quantized logits.
// JSONL rows: id (WAV stem), hyp (Python text), optional tokens.
func TestHaasCPUParity(t *testing.T) {
	lib := requireEnv(t, "VRC_TSUYAKU_TEST_ORT_LIB")
	bundle := requireEnv(t, "VRC_TSUYAKU_TEST_HAAS_BUNDLE")
	wavDir := requireEnv(t, "VRC_TSUYAKU_TEST_HAAS_WAV_DIR")
	e, err := NewEngine(lib)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	refs := readReferences(t, "VRC_TSUYAKU_TEST_HAAS_REF_INT8")
	h := loadTestHaas(t, e, bundle)
	for i, ref := range refs {
		audio := readTestWAV(t, wavDir, ref.ID)
		tokens, _, err := h.tokens(t.Context(), audio, nil)
		if err != nil {
			t.Fatalf("%s: %v", ref.ID, err)
		}
		text, err := h.vocab.decode(tokens)
		if ref.Tokens != nil && !slices.Equal(tokens, ref.Tokens) {
			t.Fatalf("%s: tokens %v, want %v", ref.ID, tokens, ref.Tokens)
		}
		if err != nil || text != ref.Hyp {
			t.Fatalf("%s: got %q, want %q, tokens %v, error %v", ref.ID, text, ref.Hyp, tokens, err)
		}
		if (i+1)%50 == 0 {
			t.Logf("%d/%d identical", i+1, len(refs))
		}
	}
	t.Logf("%d/%d identical", len(refs), len(refs))
}
