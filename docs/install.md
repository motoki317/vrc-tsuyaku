# Install VRC Tsuyaku

## Windows

Use 64-bit Windows 11 or 64-bit Windows 10 (version 2004 or later). In one test with the default models, the app used up to 4.8 GB of memory and 3.2 GB of disk space.

1. Download [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip).
2. Right-click the zip file and select “Extract All”. Extract it outside `Program Files` and folders that OneDrive backs up (such as Desktop and Documents), because the app saves its settings and several gigabytes of models in the extracted folder. The suggested destination works if the zip is in your Downloads folder.
3. Double-click `vrc-tsuyaku.exe` in the extracted folder. The app is not signed, so if Windows says “Windows protected your PC”, click “More info”, then “Run anyway”. When a console window and a browser page open, continue with [First launch](#first-launch).
   <!-- Needs a Windows screenshot (English UI, 1200 px wide, cropped to the dialog): the SmartScreen dialog after “More info”, with the “Run anyway” button visible. -->

### How much memory and disk it uses {#memory-and-disk-use}

VRC Tsuyaku needs memory and disk space on top of what VRChat uses. On one Windows 11 PC with an Intel Core i9-12900K and 96 GB of RAM, it used up to 4.8 GB of memory and 3.2 GB of disk with the default models while translating both My voice and Others' voices. With [PLaMo 3 Translate 0.8B](./settings/languages.md#translation), it used 2.6 GB of memory and 2.0 GB of disk. These are measurements on that PC, not tested minimums.

## Linux

Download [vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz), extract it and run `vrc-tsuyaku/vrc-tsuyaku`. Use PulseAudio or PipeWire with `pipewire-pulse`. “Others' voices” has been tested with playback programs, not with VRChat under Proton.

## First launch

Follow the setup page in your browser. If your chatbox stays empty, enable OSC in VRChat: Action Menu → Options → OSC → Enabled.

![The Download all button below the language choices](./assets/setup.png)

## Update or uninstall

First exit the app with Exit at the top of its page. Your settings and models are in the [data folder](./settings/index.md#data-folder), which defaults to the folder that holds `vrc-tsuyaku.exe`.

- **Update**: Extract the latest [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip) and copy `vrc-tsuyaku.exe` over the old one. The zip holds only this file, so your settings and models stay. On Linux, extract the latest tar.gz where you extracted the old one.
- **Uninstall**: Delete the folder that holds `vrc-tsuyaku.exe`. If you started the app with `-data-dir`, also delete the folder it names. The app writes nothing anywhere else.
