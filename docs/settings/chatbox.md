# Chatbox

“My voice” sends each translation to your VRChat chatbox over [OSC](https://docs.vrchat.com/docs/osc-overview). If your chatbox stays empty, enable OSC as in [First launch](../install.md#first-launch).

## Give readers more time

In Settings → Chatbox, adjust the [minimum message display time](#minimum-message-display-time). Use the preview to see how long each page stays visible.

![Chatbox settings with a message preview](../assets/chatbox.png)

## Minimum message display time

Because each new message replaces the previous one, the app waits to give readers time to finish. With default settings, it sends the next message within about 14 seconds of translation, even if the previous message’s display time has not ended.

Each viewer sets a timeout in VRChat. Their chatbox hides the message after that timeout (at most 60 seconds), even if you set a longer display time.

### Fixed added time

Sets the base seconds added to each page (1–10, default 2). This gives viewers time to notice a message before reading it.

### Time adjustment by message length

Sets the multiplier (1–8, default 2) for the estimated time to read the message aloud. The app adds this result to the fixed added time.
