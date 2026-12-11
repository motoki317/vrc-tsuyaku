# VRC Tsuyakuのインストール

[English](https://github.com/motoki317/vrc-tsuyaku/blob/main/docs/install.md)

## Windows

64ビット版のWindows 11、または64ビット版のWindows 10（バージョン2004以降）が必要です。

1. [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip)をダウンロードします。
2. zipの中の`vrc-tsuyaku.exe`を保管用の新しいフォルダーに取り出します。設定とモデルは実行ファイルと同じ場所に保存されるので、`Program Files`やOneDriveがバックアップするフォルダーは避けてください。
3. `vrc-tsuyaku.exe`をダブルクリックします。アプリには署名がありません。「WindowsによってPCが保護されました」と表示されたら、「詳細情報」→「実行」を選んでください。

## Linux

[vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz)を展開し、`vrc-tsuyaku/vrc-tsuyaku`を実行します。PulseAudio、または`pipewire-pulse`を入れたPipeWireが必要です。「相手の声」はテスト用の再生プログラムで確認していますが、Proton上のVRChatでは未確認です。

## 初回起動

ブラウザーに開いた画面に沿ってセットアップします。チャットボックスに何も表示されない場合は、VRChatのアクションメニューでOptions → OSC → Enabledを選んでください。

![「すべてダウンロード」がある最初の画面](https://raw.githubusercontent.com/motoki317/vrc-tsuyaku/main/docs/assets/setup.ja.png)

## 更新・アンインストール

先にアプリを終了してください。更新するには、もう一度ダウンロードして実行ファイルだけを置き換えます。設定とモデルは残ります。アンインストールするには、フォルダーごと削除します。アプリはこのフォルダーの外に何も書き込みません。
