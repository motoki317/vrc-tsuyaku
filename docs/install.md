# Install VRC Tsuyaku

## Windows

64-bit Windows 11 or Windows 10 (version 2004 or later) · 3.2 GB of RAM free while VRChat runs · 2 GB of disk space

1. Download [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip).
2. Right-click the zip file and select **Extract All**. Use the suggested folder under Downloads. Avoid `Program Files` and folders backed up by OneDrive.
3. Double-click `vrc-tsuyaku.exe` in the extracted folder. If Windows warns about the unsigned app, select **More info → Run anyway**.
4. VRC Tsuyaku opens a page in your browser. Continue on that page with [First launch](#first-launch).

## Linux

1. Download [vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz).
2. Extract the archive and run `vrc-tsuyaku/vrc-tsuyaku`.

Use PulseAudio or PipeWire with `pipewire-pulse`. **Others' voices** is untested in VRChat under Proton.

## First launch

1. Choose your languages, select **Download all**, and accept the license of the translation model.

   ![The Download all button below the language choices](./assets/setup.png)

2. When the download finishes, select **Next**.
3. In VRChat, select Action Menu → Options → OSC → Enabled. OSC allows VRC Tsuyaku to write in your chatbox.
4. Return to the VRC Tsuyaku page in your browser. Turn on **My voice** and **Others' voices**, then speak.

   ![Both voice switches at the bottom of the Translation screen](./assets/flows.png)

## Update or uninstall

Before you update or uninstall, select **Exit** at the top of the VRC Tsuyaku page.

- **Update**: On Windows, extract the latest [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip) and replace only `vrc-tsuyaku.exe`. On Linux, extract the latest tar.gz in the same location.
- **Uninstall**: Delete the extracted app folder. If you started VRC Tsuyaku with `-data-dir`, also delete the [data folder](./settings/index.md#data-folder) that it names.
