# Haas ONNX export

Convert [Haas-ja-v1.0](https://huggingface.co/third-intelligence/Haas-ja-v1.0) to ONNX for the Japanese recognizer. The app never runs this tool.

## Export

Run from this directory on Linux with [uv](https://docs.astral.sh/uv/).

```sh
export HAAS_NEMO=/path/to/Haas-ja-v1.0.nemo
export HAAS_CHECKPOINT_REVISION=the-hugging-face-commit-of-that-checkpoint
export HAAS_BUNDLE=/path/to/a-new-empty-folder
./export.sh
```

## Checks

```sh
uv run --locked python -m unittest discover -v
```

See the [runtime contract and measured parity](../../docs/development/haas-export.md).
