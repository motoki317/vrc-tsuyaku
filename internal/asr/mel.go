// Reimplements Haas-ASR MelFrontend (Apache-2.0),
// https://github.com/third-intelligence/Haas-ASR/blob/b4c7a4f/ondevice/common/runtime.py.
package asr

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"gonum.org/v1/gonum/dsp/fourier"
)

const (
	melBands = 128
	fftSize  = 512
	bins     = fftSize/2 + 1
)

type melFrontend struct {
	window [400]float32
	bank   [melBands][bins]float32
}

func readFloats(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) != binary.Size(dst) {
		return fmt.Errorf("unexpected mel file size for %s: %d", path, len(b))
	}
	_, err = binary.Decode(b, binary.LittleEndian, dst)
	return err
}

func loadMel(files catalog.HaasFiles) (*melFrontend, error) {
	m := new(melFrontend)
	if err := readFloats(files.Window, &m.window); err != nil {
		return nil, err
	}
	if err := readFloats(files.Filterbank, &m.bank); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *melFrontend) features(audio []float32) []float32 {
	const hop = 160
	frames := len(audio) / hop
	signal := make([]float32, len(audio)+len(m.window))
	var previous float32
	for i, x := range audio {
		signal[i+len(m.window)/2] = x - 0.97*previous
		previous = x
	}
	fft := fourier.NewFFT(fftSize)
	var input [fftSize]float64
	var spectrum [bins]complex128
	var power [bins]float32
	mel := make([]float32, melBands*frames)
	for t := range frames {
		for j, w := range m.window {
			input[(fftSize-len(m.window))/2+j] = float64(w * signal[t*hop+j])
		}
		fft.Coefficients(spectrum[:], input[:])
		for i, z := range spectrum {
			r, im := float32(real(z)), float32(imag(z))
			power[i] = r*r + im*im
		}
		for band := range m.bank {
			var energy float32
			for i, w := range m.bank[band] {
				energy += w * power[i]
			}
			mel[band*frames+t] = float32(math.Log(float64(energy + 0x1p-24)))
		}
	}
	for band := range melBands {
		values := mel[band*frames : (band+1)*frames]
		var sum, variance float64
		for _, v := range values {
			sum += float64(v)
		}
		mean := sum / float64(frames)
		for _, v := range values {
			d := float64(v) - mean
			variance += d * d
		}
		scale := math.Sqrt(variance/float64(frames-1)) + 1e-5
		for i, v := range values {
			values[i] = float32((float64(v) - mean) / scale)
		}
	}
	return mel
}
