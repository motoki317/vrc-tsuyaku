# Languages and models

The spoken language you choose for each flow sets its speech recognition model. Both flows share one translation model.

## Speech recognition

| Spoken language | Model |
|---|---|
| Japanese | [Haas-ja-v1.5](https://huggingface.co/third-intelligence/Haas-ja-v1.5) |
| English | [Parakeet TDT 0.6B v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) |
| Bulgarian, Croatian, Dutch, Estonian, French, German, Hungarian, Italian, Latvian, Lithuanian, Polish, Portuguese, Russian, Slovak, Slovenian, Spanish, Swedish | [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) |
| "Detect" (Others' voices only) | Parakeet TDT 0.6B v3 |

Japanese recognition omits fillers such as “um” and false starts from the transcript.

"Detect" recognizes each phrase in English, the languages in the v3 row, and Czech, Danish, Greek, Finnish, Maltese, Romanian, and Ukrainian. It does not recognize Japanese.

## Translation

[PLaMo 3 Translate 2B](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF) or [0.8B](https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF) translates into 54 target languages, Easy Japanese (やさしい日本語) among them. PLaMo does not support Portuguese, Swedish, or the seven languages that only "Detect" recognizes as source languages, so translations from them may be wrong.

Both models are under the [PLaMo Community License](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF/blob/4f672106b847200bfdc0f6af6c321cd94eba1aed/LICENSE/en). Article 2 states:

> The USER must be 18 years of age or older, or have reached the age of legal capacity in the USER's country of residence, unless the USER's legal guardian or legal representative has consented to this AGREEMENT on the USER's behalf.

Article 5(4) applies when other players read your translations in the chatbox. The app does not add the notice that it asks for, so you must give it yourself:

> When providing the OUTPUT (including any dataset containing the OUTPUT) to a third party or making it publicly available, the USER must indicate, in a manner recognizable to the recipients, that the terms of this AGREEMENT apply to any model trained using such OUTPUT.
