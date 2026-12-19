# Install VRC Tsuyaku

## Windows

64-bit Windows 11 or Windows 10 (version 2004 or later) · Up to 4.8 GB RAM · 3.2 GB disk

1. Download [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip).
2. Right-click the zip → **Extract All**. Use the suggested folder under Downloads. Avoid `Program Files` and folders backed up by OneDrive.
3. Double-click `vrc-tsuyaku.exe` in the extracted folder. If Windows warns about the unsigned app: **More info → Run anyway**.
4. Continue with [First launch](#first-launch) in your browser.

## Linux

Download [vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz), extract it and run `vrc-tsuyaku/vrc-tsuyaku`. Use PulseAudio or PipeWire with `pipewire-pulse`. “Others’ voices” is untested in VRChat under Proton.

## First launch

Choose your languages and follow the setup steps in your browser.

![The Download all button below the language choices](./assets/setup.png)

**Empty chatbox?** In VRChat: Action Menu → Options → OSC → Enabled.

## Update or uninstall

Select **Exit** at the top of the page first.

- **Update**: On Windows, extract the latest [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip) and replace only `vrc-tsuyaku.exe`. On Linux, extract the latest tar.gz in the same location.
- **Uninstall**: Delete the extracted app folder. If you started the app with `-data-dir`, also delete the [data folder](./settings/index.md#data-folder) it names.
