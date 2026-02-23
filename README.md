# Discord File Bot

Discord に投稿された PDF / Office ファイルを画像化して表示するボットです。
Web ページのローリングスクリーンショットにも対応しています。

## 機能

- 添付ファイルの自動変換（PDF, Excel, Word, PowerPoint）
  - PDF は `pdftoppm` でページごとの JPEG に変換
  - Office ファイルは LibreOffice で PDF に変換してから画像化
  - 変換結果は元メッセージのスレッド（なければチャンネル）へ 10 枚ずつ送信
- スラッシュコマンド `/convert`
- メッセージ右クリック → アプリ
  - 「ファイルを画像化」
  - 「ページをスクリーンショット」（本文・Embed 内の URL を撮影）
- URL のスクリーンショットはページ全体を 1600px ごとに分割して送信
- Cloudflare のエラーページを検出して通知

## 環境変数

| 変数 | 必須 | 説明 |
| --- | --- | --- |
| `DISCORD_TOKEN` | はい | Discord ボットトークン |

`.env` に記述してください（`docker run --env-file .env` で読み込みます）。

```dotenv
DISCORD_TOKEN=your-token-here
```

## Docker での使い方

```bash
echo 'DISCORD_TOKEN=your-token-here' > .env

./manage.sh            # 対話メニュー
./manage.sh start      # 起動
./manage.sh logs-f     # ログをリアルタイム表示
./manage.sh rebuild    # リビルドして起動
```

コンテナ名・イメージ名は `discord-file-bot` です。手動でビルドする場合:

```bash
docker build -t discord-file-bot .
docker run -d --name discord-file-bot --env-file .env discord-file-bot
```

## ローカルでビルド・実行する

Go 1.27 以上と、以下のコマンドが必要です。

- `pdftoppm`（poppler-utils）
- `libreoffice`
- Playwright の Chromium（初回のみインストール）

```bash
go mod download
go run github.com/mxschmitt/playwright-go/cmd/playwright install chromium
go build -o discord-converter .
DISCORD_TOKEN=your-token-here ./discord-converter
```

Debian/Ubuntu 系の必要パッケージ例:

```bash
sudo apt install poppler-utils libreoffice fonts-ipaexfont-gothic fonts-ipaexfont-mincho
```

## 開発メモ

- Playwright Go のモジュールパスは v0.6100.0 以降
  `github.com/mxschmitt/playwright-go` に変更されています。
- `go test ./...` は Discord へ接続せず、純粋なヘルパー関数のみを検証します。
