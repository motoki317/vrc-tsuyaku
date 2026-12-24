# Languages and models

Choose a spoken language for each voice. Both use the same translation model.

## Speech recognition

| Spoken language | Model |
|---|---|
| Japanese | [Haas-ja-v1.5](https://huggingface.co/third-intelligence/Haas-ja-v1.5) |
| English | [Parakeet TDT 0.6B v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) |
| Bulgarian, Croatian, Dutch, Estonian, French, German, Hungarian, Italian, Latvian, Lithuanian, Polish, Portuguese, Russian, Slovak, Slovenian, Spanish, Swedish | [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) |
| Detect (Others’ voices only) | Parakeet TDT 0.6B v3 |

**Detect skips Japanese.** Select Japanese instead. Detect also recognizes Czech, Danish, Finnish, Greek, Maltese, Romanian and Ukrainian.

## Streaming {#live-drafts}

![Streaming switches in Settings → Languages and models](../assets/streaming.png)

See words and translations as people speak. Only “My voice” sends updates to the [chatbox](chatbox.md).

**CPU:** Streaming uses more CPU. With both switches on, the final translation can take a few seconds longer.

## Translation

[PLaMo Community License](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF/blob/784723518cc5a92bdca184a79b4b9934c9543b2d/LICENSE/en)

[PLaMo 3 Translate 2B](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF) or [0.8B](https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF) · 54 target languages, including Easy Japanese.

**Unsupported sources:** Portuguese, Swedish and the seven Detect-only languages may translate incorrectly.
