# 言語とモデル

「自分の声」と「相手の声」で音声の言語を選びます。翻訳モデルは共通です。

## 音声認識 {#speech-recognition}

| 音声の言語 | モデル |
|---|---|
| 日本語 | [Haas-ja-v1.5](https://huggingface.co/third-intelligence/Haas-ja-v1.5) |
| 英語 | [Parakeet TDT 0.6B v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) |
| イタリア語、エストニア語、オランダ語、クロアチア語、スウェーデン語、スペイン語、スロバキア語、スロベニア語、ドイツ語、ハンガリー語、フランス語、ブルガリア語、ポーランド語、ポルトガル語、ラトビア語、リトアニア語、ロシア語 | [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) |
| 自動判定（「相手の声」のみ） | Parakeet TDT 0.6B v3 |

**「自動判定」は日本語を認識しません。**「日本語」を選んでください。「自動判定」ではチェコ語、デンマーク語、フィンランド語、ギリシャ語、マルタ語、ルーマニア語、ウクライナ語も認識できます。

## ストリーミング {#live-drafts}

![「設定」→「言語とモデル」の「ストリーミング」スイッチ](../../assets/streaming.ja.png)

話している途中から認識結果と翻訳が表示されます。[チャットボックス](chatbox.md)に途中の結果を送るのは「自分の声」だけです。

**CPU負荷**：オンにすると負荷が増えます。「自分の声」と「相手の声」の両方をオンにすると、翻訳の確定が数秒遅れることがあります。

## 翻訳 {#translation}

[PLaMoコミュニティライセンス](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF/blob/784723518cc5a92bdca184a79b4b9934c9543b2d/LICENSE/ja)

[PLaMo 3 Translate 2B](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF)または[0.8B](https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF) · やさしい日本語を含む54言語に翻訳できます。

**翻訳元として未対応**：ポルトガル語、スウェーデン語、「自動判定」でのみ認識できる7言語は誤訳することがあります。
