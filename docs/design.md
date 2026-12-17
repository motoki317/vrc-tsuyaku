# How it works

VRC Tsuyaku translates speech in VRChat on your PC’s CPU. Your words appear in your chatbox. Other players’ words appear in your browser.

## Two flows: My voice and Others’ voices

The Translation screen has a switch for each flow, and each flow has its own spoken language and translation language.

- My voice listens to your microphone. The app sends each translation to your VRChat chatbox over OSC, where other players can read it, and shows it on the page. Because each new chatbox message replaces the previous one, the app waits before sending the next message so readers have time to finish ([Chatbox](settings/chatbox.md)).
- Others’ voices listens to everything that VRChat plays, including songs and videos. Its translations appear only on the page, because they are for you.

## From speech to translation

Both flows run the same steps and keep phrases in the order they were spoken:

1. The app splits speech into phrases at pauses.
2. A speech recognition model writes down each phrase, using the spellings in your [glossary](settings/glossary.md).
3. PLaMo translates the phrase, with the recent phrases of the same flow as context.

[Languages and models](settings/languages.md) lists the model for each language.

## Everything stays on your PC

Every model runs on your CPU, alongside VRChat. You need no account, API key, or graphics card for translation.

- Downloads start only when you ask for them. [THIRD_PARTY_NOTICES.md](https://github.com/motoki317/vrc-tsuyaku/blob/main/THIRD_PARTY_NOTICES.md) lists where each download comes from.
- The only other internet request checks GitHub for updates, once per launch.
- The app sends chatbox messages over OSC to the address in Settings → Chatbox, `127.0.0.1:9000` by default.
- The app listens only on `127.0.0.1`, so other computers cannot reach it. Other web pages in your browser cannot control it.
- The app keeps its settings and downloads in its [data folder](settings/index.md#data-folder), writes nowhere else, and never saves transcripts.
