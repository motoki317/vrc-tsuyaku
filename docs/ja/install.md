# VRC Tsuyakuのインストール

## Windows {#windows}

64ビット版のWindows 11、または64ビット版のWindows 10（バージョン2004以降）が必要です。

1. [vrc-tsuyaku-windows.zip](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-windows.zip)をダウンロードします。
2. zipの中の`vrc-tsuyaku.exe`を、そのまま置いておける新しいフォルダーに展開します。設定とモデルは実行ファイルと同じフォルダーに保存されるので、`Program Files`やOneDriveがバックアップするフォルダーは避けてください。
3. `vrc-tsuyaku.exe`をダブルクリックします。アプリには署名がないため、「WindowsによってPCが保護されました」と表示されたら、「詳細情報」→「実行」を選んでください。

## Linux {#linux}

[vrc-tsuyaku-linux.tar.gz](https://github.com/motoki317/vrc-tsuyaku/releases/latest/download/vrc-tsuyaku-linux.tar.gz)をダウンロードして展開し、`vrc-tsuyaku/vrc-tsuyaku`を実行します。PulseAudio、または`pipewire-pulse`を入れたPipeWireが必要です。「相手の声」はテスト用の再生プログラムで確認していますが、Proton上のVRChatでは確認していません。

## 初回起動 {#first-launch}

ブラウザーに開いた画面に沿ってセットアップします。チャットボックスに何も表示されない場合は、VRChatでOSCを有効にしてください。アクションメニューでOptions → OSC → Enabledを選びます。

![「すべてダウンロード」がある最初の画面](../assets/setup.ja.png)

## 更新・アンインストール {#update-or-uninstall}

先にアプリを終了してください。更新するには、最新版をダウンロードして実行ファイルだけを置き換えます。設定とモデルはそのまま残ります。アンインストールするには、アプリのフォルダーごと削除します。アプリはこのフォルダーの外に何も書き込みません。
