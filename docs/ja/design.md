# しくみ

VRC Tsuyakuは、VRChatでの会話をPCのCPUで翻訳し、声をどこにも送りません。

<FlowDiagram
  aria-label="自分の声の翻訳はブラウザーとVRChatのチャットボックスに、相手の声の翻訳はブラウザーだけに表示されます。インターネットに接続するのはダウンロードと更新の確認のときだけです。"
  pc="自分のPC"
  microphone="マイク"
  audio="VRChatの音声"
  browser="ブラウザー"
  chatbox="VRChatのチャットボックス"
  downloads="手動でダウンロード"
  updates="起動ごとに1回更新を確認"
  internet="インターネット"
/>

## 「自分の声」と「相手の声」 {#two-flows-my-voice-and-others-voices}

![「翻訳」画面下部の両方のスイッチと「自分の声」の「チャットボックス」](../assets/flows.ja.png)

「相手の声」には、歌や動画などVRChatが再生するすべての音が含まれます。

## 音声から翻訳まで {#from-speech-to-translation}

話の切れ目ごとに、[音声認識](settings/languages.md) → [単語登録](settings/glossary.md)の表記を反映 → 文脈に沿って翻訳します。

## すべてPCの中で動く {#everything-stays-on-your-pc}

アカウント、APIキー、GPUは不要です。

- **保存するもの**：[データフォルダー](settings/index.md#data-folder)内の設定とダウンロードしたファイル
- **保存しないもの**：音声、文字起こし、翻訳
- **[チャットボックス](settings/chatbox.md)**：図のOSCアドレスは既定値です。
