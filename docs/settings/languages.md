# Languages and models

Choose a spoken language for each voice. Both use the same translation model.

## Speech recognition

| Spoken language | Model |
|---|---|
| Japanese | [Haas-ja-v1.5](https://huggingface.co/third-intelligence/Haas-ja-v1.5) |
| English | [Parakeet TDT 0.6B v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) |
| Other spoken languages | [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) |
| Detect (Others’ voices only) | Parakeet TDT 0.6B v3 |

**Detect skips Japanese.** Select Japanese instead. Detect also recognizes Czech, Danish, Finnish, Greek, Maltese, Romanian and Ukrainian.

## Streaming {#live-drafts}

![Streaming switches in Settings → Languages and models](../assets/streaming.png)

See words and translations as people speak. Only “My voice” sends updates to the [chatbox](chatbox.md).

- **CPU:** Streaming uses more CPU. With both switches on, the final translation can take a few seconds longer.
- **Before downgrading to v0.5.0:** Turn both switches off so v0.5.0 can read `settings.yaml`.

## Translation

Under the [PLaMo Community License](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF/blob/4f672106b847200bfdc0f6af6c321cd94eba1aed/LICENSE/en):

- **Age (Art. 2):** Be at least 18 or of legal age in your country, or get consent from your legal guardian or representative.
- **Sharing translations (Art. 5(4)):** Show recipients that the license applies to models trained on the translations. The app does not add this notice to the chatbox.

::: details License text
> The USER must be 18 years of age or older, or have reached the age of legal capacity in the USER's country of residence, unless the USER's legal guardian or legal representative has consented to this AGREEMENT on the USER's behalf.

> When providing the OUTPUT (including any dataset containing the OUTPUT) to a third party or making it publicly available, the USER must indicate, in a manner recognizable to the recipients, that the terms of this AGREEMENT apply to any model trained using such OUTPUT.
:::

[PLaMo 3 Translate 2B](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF) or [0.8B](https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF) · 54 target languages, including Easy Japanese.

**Unsupported sources:** Portuguese, Swedish and the seven Detect-only languages may translate incorrectly.
