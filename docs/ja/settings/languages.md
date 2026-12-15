# 言語とモデル

## 音声認識 {#speech-recognition}

| 音声の言語 | モデル |
|---|---|
| 日本語 | [Haas-ja-v1.0](https://huggingface.co/third-intelligence/Haas-ja-v1.0) |
| 英語 | [Parakeet TDT 0.6B v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) |
| ブルガリア語、クロアチア語、オランダ語、エストニア語、フランス語、ドイツ語、ハンガリー語、イタリア語、ラトビア語、リトアニア語、ポーランド語、ポルトガル語、ロシア語、スロバキア語、スロベニア語、スペイン語、スウェーデン語 | [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) |
| 「自動判定」 | Parakeet TDT 0.6B v3 |

「自動判定」が認識するのは、英語、Parakeet TDT 0.6B v3の行の言語、そしてチェコ語、デンマーク語、ギリシャ語、フィンランド語、マルタ語、ルーマニア語、ウクライナ語です。日本語は認識しません。

ポルトガル語、スウェーデン語と、「自動判定」でしか認識しない7言語は、PLaMoの対応言語に含まれていません。これらの言語の翻訳は誤ることがあります。

## 翻訳 {#translation}

[PLaMo 3 Translate 2B](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF)または[0.8B](https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF)が、やさしい日本語を含む54の言語に翻訳します。

どちらのモデルにも[PLaMoコミュニティライセンス](https://huggingface.co/pfnet/plamo-3-translate-2b-GGUF/blob/4f672106b847200bfdc0f6af6c321cd94eba1aed/LICENSE/ja)が適用されます。第2条には次のように定められています。

> ユーザーは、18歳以上又はその居住国で単独で契約を締結できる年齢に達していなければならない。但し、ユーザーの親権者又は法定代理人が本契約をユーザーが締結することに同意している場合はこの限りではない。

ほかのプレイヤーがチャットボックスであなたの翻訳を読む場合は、第5条第4項が適用されます。この条項が求める表示をアプリは付けないので、あなた自身が表示する必要があります。

> ユーザーは、生成物（生成物を含むデータセットを含む。）を第三者に提供又は公開する場合、当該生成物を利用して学習したモデルには本契約の条件が適用される旨を、当該第三者が認識できる方法で表示しなければならない。
