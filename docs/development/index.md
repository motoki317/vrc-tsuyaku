# Development

[AGENTS.md](https://github.com/motoki317/vrc-tsuyaku/blob/main/AGENTS.md) holds the repository's rules.

## Build and run

On x86-64 Linux or in WSL, with Nix:

```sh
nix develop -c just build
./dist/vrc-tsuyaku -data-dir ~/vrc-tsuyaku-data
```

Without Nix, on Linux or Windows, install Go 1.26 or later and Node.js 24. Then build the page and the executable:

```sh
npm --prefix web ci --ignore-scripts
npm --prefix web run build
CGO_ENABLED=0 go build ./cmd/vrc-tsuyaku
```

In PowerShell, set `$env:CGO_ENABLED = "0"` before `go build`.

Use `-data-dir` as shown above to keep the [data folder](../settings/index.md#data-folder) outside the checkout.

## Checks

```sh
nix develop -c just lint test
nix develop -c sh -c 'just web && GOOS=windows go build -o /dev/null ./...'
```

A test that needs models or audio skips unless its `VRC_TSUYAKU_TEST_*` variables are set. The doc comment of each such test names its variables and its command.

## Pipeline

[Run](https://github.com/motoki317/vrc-tsuyaku/blob/main/internal/pipeline/pipeline.go) connects the stages of both flows:

| Stage | Package |
|---|---|
| Capture 16 kHz mono audio from WASAPI or PulseAudio | `internal/audio` |
| Split speech into phrases with Silero VAD | `internal/vad`, `internal/asr` |
| Recognize each phrase with Haas or Parakeet | `internal/asr` |
| Fix glossary spellings and select entries for translation | `internal/glossary` |
| Translate with PLaMo using recent phrases from the same flow | `internal/translate` |
| Show translations in the browser. For the microphone flow, also send timed chatbox messages over OSC | `internal/pipeline`, `internal/chatbox` |

The Go app loads ONNX Runtime without cgo and starts llama.cpp as a child process. The [HTTP handler](https://github.com/motoki317/vrc-tsuyaku/blob/main/cmd/vrc-tsuyaku/http.go) serves the page and rejects requests from other web pages.

## Docs

This site builds from `docs/` with VitePress. `npm ci && npm run dev` in `docs/` serves a preview that reloads on each edit.

## Release

Pushing a `v*` tag publishes a release with no draft step. The comment above the `release` recipe in the [justfile](https://github.com/motoki317/vrc-tsuyaku/blob/main/justfile) lists the steps before the push.
