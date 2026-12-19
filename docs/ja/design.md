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

「翻訳」画面には「自分の声」と「相手の声」のスイッチがあります。音声の言語と翻訳先の言語も、それぞれに設定します。

![「翻訳」画面下部の「自分の声」と「相手の声」のスイッチ](../assets/flows.ja.png)

ほかのプレイヤーには、あなたの言葉の翻訳が[チャットボックス](settings/chatbox.md)に表示されます。「相手の声」には、歌や動画などVRChatが再生するすべての音が含まれます。

## 音声から翻訳まで {#from-speech-to-translation}

どちらも話された順にフレーズを処理します。

1. 話の切れ目で、音声をフレーズに分けます。
2. 音声認識モデルが各フレーズを文字に起こします。[単語登録](settings/glossary.md)した単語は、その表記で書きます。
3. PLaMoが、同じ側（「自分の声」または「相手の声」）の直前のフレーズを文脈として翻訳します。

言語ごとのモデルは[言語とモデル](settings/languages.md)にあります。

## すべてPCの中で動く {#everything-stays-on-your-pc}

モデルはすべてCPUで、VRChatと同時に動きます。翻訳にアカウント、APIキー、グラフィックボードは要りません。

- ダウンロードの取得元は[THIRD_PARTY_NOTICES.md](https://github.com/motoki317/vrc-tsuyaku/blob/main/THIRD_PARTY_NOTICES.md)に記載しています。更新の確認先はGitHubです。
- チャットボックスのメッセージは、「設定」→「チャットボックス」のアドレス（既定は`127.0.0.1:9000`）にOSCで送ります。
- アプリは`127.0.0.1`でだけ待ち受けるので、ほかのPCからは接続できません。ブラウザーで開いたほかのWebページからも操作できません。
- 設定とダウンロードは[データフォルダー](settings/index.md#data-folder)に保存し、それ以外の場所には書き込みません。聞き取った内容や翻訳は保存しません。
