# Haas export

[tools/haas-export](https://github.com/motoki317/vrc-tsuyaku/tree/main/tools/haas-export) converts Haas-ja-v1.0 to ONNX for the Japanese recognizer.

## Runtime contract

These implementations define the bundle files, tensor shapes and decoding rules:

- [internal/asr/haas.go](https://github.com/motoki317/vrc-tsuyaku/blob/main/internal/asr/haas.go) and [internal/asr/vocab.go](https://github.com/motoki317/vrc-tsuyaku/blob/main/internal/asr/vocab.go): the Go recognizer
- [haas_full_onnx.py](https://github.com/motoki317/vrc-tsuyaku/blob/main/tools/haas-export/haas_full_onnx.py): its Python reference. `TestHaasCPUParity` in `internal/asr` requires the Go recognizer to give the reference's text on every clip.

## Measured parity

The app downloads only the int8 encoder. With the fp32 encoder, the Python reference gives the same transcripts as the original model in NeMo 2.7.3, on 600 Japanese clips from FLEURS, ReazonSpeech and SpeechBSD, on Linux and on native Windows. With the int8 encoder, 196 of the 600 transcripts differ from those of fp32, and the error rates stay close:

| Dataset | fp32 CER | int8 CER |
| --- | --- | --- |
| FLEURS | 3.77% | 4.02% |
| ReazonSpeech | 4.64% | 4.36% |
| SpeechBSD | 6.65% | 6.59% |

CER is the strict character error rate of jacer 1.2.0, micro-averaged over each dataset. The measurements ran ONNX Runtime 1.31.1 with four threads on a Linux CPU.
