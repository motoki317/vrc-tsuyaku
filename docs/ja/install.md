# VRC Tsuyakuのインストール

## Windows {#windows}

64ビット版のWindows 11またはWindows 10（バージョン2004以降） · VRChatの起動中にメモリの空き3.2 GB · ディスク2 GB

1. [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip)をダウンロードします。
2. zipファイルを右クリック → **すべて展開**を選びます。「ダウンロード」内の既定の展開先を使います。`Program Files`やOneDriveのバックアップ対象のフォルダーは避けてください。
3. 展開先の`vrc-tsuyaku.exe`をダブルクリックします。署名のないアプリの警告が出たら、**詳細情報 → 実行**を選びます。
4. ブラウザーにアプリのページが開きます。そのページで[初回起動](#first-launch)に進みます。

## Linux {#linux}

[vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz)をダウンロードして展開し、`vrc-tsuyaku/vrc-tsuyaku`を実行します。PulseAudio、または`pipewire-pulse`を入れたPipeWireが必要です。Proton上のVRChatでは「相手の声」の動作は未確認です。

## 初回起動 {#first-launch}

1. 言語を選んで「すべてダウンロード」を押します。翻訳モデルのライセンスに同意します。

   ![言語の選択欄の下にある「すべてダウンロード」ボタン](../assets/setup.ja.png)

2. ダウンロードが終わったら「次へ」を押します。
3. VRChatで、アクションメニュー → Options → OSC → Enabledを選びます。これでアプリがチャットボックスに書き込めるようになります。
4. アプリのページに戻り、「自分の声」と「相手の声」をオンにします。そのあと話します。

   ![「翻訳」画面の下にある両方のスイッチ](../assets/flows.ja.png)

## 更新・アンインストール {#update-or-uninstall}

先にアプリのページ上部の「終了」を選びます。

- **更新**: Windowsでは、最新版の[vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip)を展開し、`vrc-tsuyaku.exe`だけを上書きします。Linuxでは、最新のtar.gzを前回と同じ場所に展開します。
- **アンインストール**: アプリの展開先フォルダーを削除します。`-data-dir`を付けて起動していた場合は、指定した[データフォルダー](./settings/index.md#data-folder)も削除します。
