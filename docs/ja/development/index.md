# 開発

リポジトリのルールは[AGENTS.md](https://github.com/motoki317/vrc-tsuyaku/blob/main/AGENTS.md)にあります。

## ビルドと実行 {#build-and-run}

x86-64のLinuxまたはWSLで、Nixを使う場合:

```sh
nix develop -c just build
./dist/vrc-tsuyaku -data-dir ~/vrc-tsuyaku-data
```

Nixを使わない場合は、LinuxまたはWindowsにGo 1.26以降とNode.js 26をインストールし、ページと実行ファイルをビルドします。

```sh
npm --prefix web ci --ignore-scripts
npm --prefix web run build
CGO_ENABLED=0 go build ./cmd/vrc-tsuyaku
```

PowerShellでは、`go build`の前に`$env:CGO_ENABLED = "0"`を設定します。

上記の例のように`-data-dir`を指定すると、[データフォルダー](../settings/index.md#data-folder)をチェックアウトの外に置けます。

## チェック {#checks}

```sh
nix develop -c just lint test
nix develop -c sh -c 'just web && GOOS=windows go build -o /dev/null ./...'
```

モデルや音声が必要なテストは、`VRC_TSUYAKU_TEST_*`の環境変数を設定しないとスキップされます。必要な変数と実行コマンドは、各テストのdocコメントに記載されています。

## ドキュメント {#docs}

このサイトは`docs/`からVitePressでビルドします。`docs/`で`npm ci && npm run dev`を実行すると、編集のたびに再読み込みされるプレビューが開きます。

## リリース {#release}

`v*`タグをpushすると、下書きを経ずにリリースが公開されます。push前の手順は、[justfile](https://github.com/motoki317/vrc-tsuyaku/blob/main/justfile)の`release`レシピの上にあるコメントに記載されています。
