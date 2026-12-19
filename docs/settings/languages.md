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

## Live drafts

Turn this on for “My voice” or “Others' voices” to see words as someone speaks and translations when available. Both switches default to off. Drafts can change. For the final result, VRC Tsuyaku recognizes the whole phrase again.

Only “My voice” sends drafts to the [chatbox](chatbox.md). Each message replaces the last. If no final result arrives, a wrong draft can stay visible. After a draft send attempt, the final message may wait up to 1.5 seconds for the next send slot. The chatbox never waits for an unsent draft before sending a final message.

In a CPU test (Core i9-12900K, WSL2, PLaMo 3 Translate 2B, ten 3–5 second clips per flow), drafts roughly doubled recognition work. Peak memory changed little. The first draft took 2.1–4.3 seconds from speech start (median by language). Your times will vary.

Seconds from speech end to final translation, before chatbox delivery (90th percentile, off → on):

| Spoken language | One flow | Both flows |
|---|---|---|
| Japanese | 1.91 → 2.19 | 2.29 → 4.49 |
| English | 1.90 → 2.23 | 2.55 → 5.74 |
| German | 1.93 → 2.26 | 2.77 → 5.37 |
| Detect (English or German) | 2.07 → 2.15 | 3.36 → 5.01 |

With Detect, the second flow was “My voice” in German.

Before going back to v0.5.0, turn both switches off. If either stays on, v0.5.0 rejects `settings.yaml`.

## Translation

Both PLaMo translation models are under the [PLaMo Community License](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF/blob/4f672106b847200bfdc0f6af6c321cd94eba1aed/LICENSE/en).

- Meet the age requirement in Article 2 or get consent from your legal guardian or legal representative.
- If other players read your translations in the chatbox, you must provide the notice in Article 5(4) yourself. The app does not add it.

> The USER must be 18 years of age or older, or have reached the age of legal capacity in the USER's country of residence, unless the USER's legal guardian or legal representative has consented to this AGREEMENT on the USER's behalf.

> When providing the OUTPUT (including any dataset containing the OUTPUT) to a third party or making it publicly available, the USER must indicate, in a manner recognizable to the recipients, that the terms of this AGREEMENT apply to any model trained using such OUTPUT.

[PLaMo 3 Translate 2B](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF) or [0.8B](https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF) translates into 54 target languages, Easy Japanese (やさしい日本語) among them. PLaMo does not support Portuguese, Swedish, or the seven languages that only "Detect" recognizes as source languages, so translations from them may be wrong.
