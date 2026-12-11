# How speech reaches the chatbox

Both flows use the same pipeline and keep phrases in speech order. [Run](../internal/pipeline/pipeline.go) connects the stages:

| Stage | Package |
|---|---|
| Capture 16 kHz mono audio from WASAPI or PulseAudio | `internal/audio` |
| Split speech into phrases with Silero VAD | `internal/vad`, `internal/asr` |
| Recognize each phrase with Haas or Parakeet | `internal/asr` |
| Fix [glossary](glossary.md) spellings and select entries for translation | `internal/glossary` |
| Translate with PLaMo using recent phrases from the same flow | `internal/translate` |
| Show translations in the browser. For the microphone flow, also send timed chatbox messages over OSC | `internal/pipeline`, `internal/chatbox` |

The Go app loads ONNX Runtime without cgo and starts llama.cpp as a child process. The [HTTP handler](../cmd/vrc-tsuyaku/http.go) serves the page and rejects requests from other web pages. See [Models and data](models.md) for downloads, storage and network access.
