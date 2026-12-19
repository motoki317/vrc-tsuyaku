# How it works

VRC Tsuyaku translates speech in VRChat on your PC’s CPU and sends your voice nowhere.

<FlowDiagram
  aria-label="Microphone translations go to the browser and VRChat chatbox. VRChat audio translations go only to the browser. Only downloads and update checks use the internet."
  pc="Your PC"
  microphone="Microphone"
  audio="VRChat audio"
  browser="Browser"
  chatbox="VRChat chatbox"
  downloads="Downloads you start"
  updates="Update check per launch"
  internet="Internet"
/>

## Two flows: My voice and Others’ voices

The Translation screen has a switch for each flow. Each flow has its own spoken language and translation language.

![The My voice and Others’ voices switches at the bottom of the Translation screen](./assets/flows.png)

Other players see your translations in the [chatbox](settings/chatbox.md). Others’ voices includes everything VRChat plays, even songs and videos.

## From speech to translation

Both flows keep phrases in spoken order:

1. The app splits speech into phrases at pauses.
2. A speech recognition model transcribes each phrase, using the spellings in your [glossary](settings/glossary.md).
3. PLaMo translates the phrase, with recent phrases from the same flow as context.

[Languages and models](settings/languages.md) lists the model for each language.

## Everything stays on your PC

Every model runs on your CPU, alongside VRChat. Translation needs no account, API key, or graphics card.

- [THIRD_PARTY_NOTICES.md](https://github.com/motoki317/vrc-tsuyaku/blob/main/THIRD_PARTY_NOTICES.md) lists the download sources. The app checks GitHub for updates.
- Chatbox messages go over OSC to the address in Settings → Chatbox, `127.0.0.1:9000` by default.
- The app listens only on `127.0.0.1`, so other computers cannot reach it. Other web pages in your browser cannot control it.
- The app keeps settings and downloads in its [data folder](settings/index.md#data-folder), writes nowhere else, and never saves what it hears or translates.
