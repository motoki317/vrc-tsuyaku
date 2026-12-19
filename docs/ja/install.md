# VRC Tsuyakuのインストール

## Windows {#windows}

64ビット版のWindows 11、または64ビット版のWindows 10（バージョン2004以降）で動きます。既定のモデルでの実測値は、メモリが最大4.8 GB、ディスクが3.2 GBです。

1. [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip)をダウンロードします。
2. zipファイルを右クリックして「すべて展開」を選びます。アプリは設定と数GBのモデルを展開先のフォルダーに保存するため、`Program Files`やOneDriveがバックアップするフォルダー（デスクトップやドキュメントなど）以外の場所に展開してください。zipがダウンロードフォルダーにあれば、既定の展開先のままでかまいません。
3. 展開したフォルダー内の`vrc-tsuyaku.exe`をダブルクリックします。アプリには署名がないため、「WindowsによってPCが保護されました」と表示されたら、「詳細情報」→「実行」を選びます。黒いウィンドウとブラウザーの画面が開いたら、[初回起動](#first-launch)に進みます。
   <!-- Needs a Windows screenshot (Japanese UI, 1200 px wide, cropped to the dialog): the SmartScreen dialog after 「詳細情報」, with the 「実行」 button visible. -->

### メモリとディスクの使用量 {#memory-and-disk-use}

VRC TsuyakuはVRChatとは別にメモリとディスクを使います。Intel Core i9-12900K、メモリ96 GBのWindows 11のPCで「自分の声」と「相手の声」を同時に翻訳して測ると、既定のモデルではメモリを最大4.8 GB、アプリとダウンロードしたファイルでディスクを3.2 GB使いました。[PLaMo 3 Translate 0.8B](./settings/languages.md#translation)では、メモリが2.6 GB、ディスクが2.0 GBでした。これはこのPCでの測定値で、これより少ない環境で動くかは試していません。

## Linux {#linux}

[vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz)をダウンロードして展開し、`vrc-tsuyaku/vrc-tsuyaku`を実行します。PulseAudio、または`pipewire-pulse`を入れたPipeWireが必要です。「相手の声」はテスト用の再生プログラムで確認していますが、Proton上のVRChatでは確認していません。

## 初回起動 {#first-launch}

ブラウザーに開いた画面に沿ってセットアップします。チャットボックスに何も表示されない場合は、VRChatでOSCを有効にしてください。アクションメニューでOptions → OSC → Enabledを選びます。

![言語の選択欄の下にある「すべてダウンロード」ボタン](../assets/setup.ja.png)

## 更新・アンインストール {#update-or-uninstall}

まずアプリの画面上部の「終了」でアプリを終了します。設定とモデルは[データフォルダー](./settings/index.md#data-folder)にあり、データフォルダーは既定では`vrc-tsuyaku.exe`と同じフォルダーです。

- **更新**: 最新版の[vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip)を展開し、`vrc-tsuyaku.exe`を上書きします。zipの中身はこのファイルだけなので、設定とモデルは残ります。Linuxでは、最新のtar.gzを前回と同じ場所に展開します。
- **アンインストール**: `vrc-tsuyaku.exe`のあるフォルダーを削除します。`-data-dir`を付けて起動していた場合は、指定したフォルダーも削除します。アプリはこれ以外の場所に何も書き込みません。
