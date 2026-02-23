# syntax=docker/dockerfile:1

# ---- ビルドステージ ----
FROM golang:1.27-bookworm AS builder

WORKDIR /src

# 依存関係を先に取得してレイヤーキャッシュを効かせる
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/discord-converter .

# Playwright CLI を実行イメージにコピーして Chromium を導入する
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/playwright github.com/mxschmitt/playwright-go/cmd/playwright

# ---- 実行ステージ ----
FROM debian:bookworm-slim

ENV DEBIAN_FRONTEND=noninteractive \
    TZ=Asia/Tokyo \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright \
    PLAYWRIGHT_DRIVER_PATH=/ms-playwright-go

# タイムゾーン / PDF処理 (poppler) / Office変換 (LibreOffice) / 日本語フォント (IPA)
RUN apt-get update && apt-get install -y --no-install-recommends \
        tzdata \
        ca-certificates \
        poppler-utils \
        poppler-data \
        libreoffice \
        libreoffice-l10n-ja \
        libreoffice-help-ja \
        fontconfig \
        fonts-ipaexfont-gothic \
        fonts-ipaexfont-mincho \
    && ln -snf /usr/share/zoneinfo/Asia/Tokyo /etc/localtime \
    && fc-cache -fv \
    && rm -rf /var/lib/apt/lists/*

COPY --from=builder /out/playwright /usr/local/bin/playwright

# Chromium 本体と実行に必要な依存ライブラリを導入
RUN playwright install --with-deps chromium \
    && rm -rf /var/lib/apt/lists/*

COPY --from=builder /out/discord-converter /usr/local/bin/discord-converter

WORKDIR /app

CMD ["/usr/local/bin/discord-converter"]
