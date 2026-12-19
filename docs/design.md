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

![The My voice and Others’ voices switches at the bottom of the Translation screen](./assets/flows.png)

Others’ voices includes everything VRChat plays, even songs and videos.

## From speech to translation

Pauses separate phrases: [Speech recognition](settings/languages.md) → [glossary spellings](settings/glossary.md) → translation in context.

## Everything stays on your PC

No account, API key or GPU required.

- **Saved:** Settings and downloads in your [data folder](settings/index.md#data-folder).
- **Never saved:** Audio, transcripts or translations.
- **[Chatbox](settings/chatbox.md):** The diagram shows the default OSC address.
