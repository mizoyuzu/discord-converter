package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/mxschmitt/playwright-go"
)

// urlPattern は URL 抽出用の正規表現。
var urlPattern = regexp.MustCompile(`https?://[^\s\p{Z}<>"\)\]]+`)

const (
	// sliceHeight はローリングスクリーンショットの分割高さ (px)。
	sliceHeight = 1600
	// viewportWidth はビューポート幅。
	viewportWidth = 1280
	// maxPageHeight は最大ページ高さ（無限スクロール対策）。
	maxPageHeight = 16000
	// userAgent は代表的なデスクトップ Chrome のユーザーエージェント。
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
		"AppleWebKit/537.36 (KHTML, like Gecko) " +
		"Chrome/123.0.0.0 Safari/537.36"
	navigationTimeoutMS  = 45000
	postLoadWaitSec      = 2
	networkIdleTimeoutMS = 15000
	webScreenshotQuality = 85
)

var extraHeaders = map[string]string{
	"Accept-Language": "ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7",
}

// CloudflareBlockedError は Cloudflare のエラーページが表示されたことを示す。
type CloudflareBlockedError struct{}

func (e *CloudflareBlockedError) Error() string {
	return "Cloudflareのエラーページが表示されました。URLがブロックされている可能性があります。"
}

// screenshotService は Playwright のブラウザを保持する。
type screenshotService struct {
	playwright *playwright.Playwright
	browser    playwright.Browser
}

// start は Playwright とブラウザを起動する。
func (w *screenshotService) start() error {
	instance, err := playwright.Run()
	if err != nil {
		return fmt.Errorf("Playwrightの起動に失敗: %w", err)
	}
	browser, err := instance.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Args: []string{
			"--no-sandbox",
			"--disable-setuid-sandbox",
			"--disable-blink-features=AutomationControlled",
		},
		IgnoreDefaultArgs: []string{"--enable-automation"},
	})
	if err != nil {
		_ = instance.Stop()
		return fmt.Errorf("ブラウザの起動に失敗: %w", err)
	}
	w.playwright = instance
	w.browser = browser
	log.Println("Playwright browser launched")
	return nil
}

// stop はブラウザと Playwright を終了する。
func (w *screenshotService) stop() {
	if w.browser != nil {
		if err := w.browser.Close(); err != nil {
			log.Printf("ブラウザの終了に失敗: %v", err)
		}
	}
	if w.playwright != nil {
		if err := w.playwright.Stop(); err != nil {
			log.Printf("Playwrightの終了に失敗: %v", err)
		}
	}
	log.Println("Playwright browser closed")
}

// extractURLs はテキストから URL を抽出する。
func extractURLs(text string) []string {
	if text == "" {
		return nil
	}
	return urlPattern.FindAllString(text, -1)
}

// collectMessageText はメッセージ本文と Embed のテキストを連結する。
func collectMessageText(message *discordgo.Message) string {
	parts := []string{message.Content}
	for _, embed := range message.Embeds {
		if embed == nil {
			continue
		}
		if embed.URL != "" {
			parts = append(parts, embed.URL)
		}
		if embed.Description != "" {
			parts = append(parts, embed.Description)
		}
	}
	return strings.Join(parts, " ")
}

// uniqueStrings は重複を除去し、元の順序を保持する。
func uniqueStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	unique := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		unique = append(unique, item)
	}
	return unique
}

// isCloudflareErrorTitle はタイトルが Cloudflare のエラーページらしいかを判定する。
func isCloudflareErrorTitle(title string) bool {
	lower := strings.ToLower(title)
	return strings.Contains(lower, "cloudflare") &&
		(strings.Contains(lower, "error") ||
			strings.Contains(lower, "attention") ||
			strings.Contains(lower, "just a moment"))
}

// computeSliceHeight はデバイススケールを考慮した分割高さを返す。
func computeSliceHeight(imageHeight, fullHeight int) int {
	scale := 1.0
	if fullHeight > 0 {
		scale = float64(imageHeight) / float64(fullHeight)
	}
	px := int(float64(sliceHeight) * scale)
	if px < 1 {
		px = 1
	}
	return px
}

func waitForReady(page playwright.Page) error {
	err := page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{
		State:   playwright.LoadStateNetworkidle,
		Timeout: playwright.Float(networkIdleTimeoutMS),
	})
	if err != nil {
		if errors.Is(err, playwright.ErrTimeout) {
			log.Printf("networkidle待機タイムアウト: %v", err)
			return nil
		}
		return err
	}
	return nil
}

// detectCloudflareError は cf-error 系 DOM やタイトルで Cloudflare 検知時は true を返す。
func detectCloudflareError(page playwright.Page) (bool, error) {
	selectors := []string{
		"#cf-error-details",
		"#cf-error-footer",
		".cf-error-details",
		".cf-error-footer",
	}
	for _, selector := range selectors {
		element, err := page.QuerySelector(selector)
		if err != nil {
			return false, err
		}
		if element != nil {
			return true, nil
		}
	}
	title, err := page.Title()
	if err != nil {
		return false, err
	}
	return isCloudflareErrorTitle(title), nil
}

func toFloat(value any) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	default:
		return 0, fmt.Errorf("予期しない数値の型です: %T", value)
	}
}

// takeRollingScreenshot は URL のローリングスクリーンショットを撮影し、
// ページ全体を sliceHeight ごとに分割した JPEG 画像リストとして返す。
func (w *screenshotService) takeRollingScreenshot(url string) (slices [][]byte, err error) {
	defer func() {
		if err != nil {
			log.Printf("スクリーンショットエラー (%s): %v", url, err)
		}
	}()

	context, err := w.browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport:          &playwright.Size{Width: viewportWidth, Height: 900},
		DeviceScaleFactor: playwright.Float(1.5),
		Locale:            playwright.String("ja-JP"),
		TimezoneId:        playwright.String("Asia/Tokyo"),
		UserAgent:         playwright.String(userAgent),
		ExtraHttpHeaders:  extraHeaders,
		JavaScriptEnabled: playwright.Bool(true),
		IgnoreHttpsErrors: playwright.Bool(true),
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = context.Close() }()

	page, err := context.NewPage()
	if err != nil {
		return nil, err
	}
	defer func() { _ = page.Close() }()

	// Cloudflare等のボット判定を避けて正しい描画を取得するための対策
	if err := page.AddInitScript(playwright.Script{
		Content: playwright.String("Object.defineProperty(navigator, 'webdriver', {get: () => undefined});"),
	}); err != nil {
		return nil, err
	}

	if _, err := page.Goto(url, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(navigationTimeoutMS),
	}); err != nil {
		return nil, err
	}

	if err := waitForReady(page); err != nil {
		return nil, err
	}
	time.Sleep(postLoadWaitSec * time.Second)

	blocked, err := detectCloudflareError(page)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, &CloudflareBlockedError{}
	}

	// ページ全体の高さを取得
	heightValue, err := page.Evaluate(
		"Math.max(document.body.scrollHeight, document.documentElement.scrollHeight)",
	)
	if err != nil {
		return nil, err
	}
	height, err := toFloat(heightValue)
	if err != nil {
		return nil, err
	}
	fullHeight := int(math.Min(height, maxPageHeight))

	// 全ページスクリーンショットを撮影
	fullScreenshot, err := page.Screenshot(playwright.PageScreenshotOptions{
		FullPage: playwright.Bool(true),
		Type:     playwright.ScreenshotTypePng,
	})
	if err != nil {
		return nil, err
	}

	img, err := png.Decode(bytes.NewReader(fullScreenshot))
	if err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	imgWidth, imgHeight := bounds.Dx(), bounds.Dy()

	slicePx := computeSliceHeight(imgHeight, fullHeight)

	for y := 0; y < imgHeight; {
		bottom := min(y+slicePx, imgHeight)
		cropped := cropImage(img, 0, y, imgWidth, bottom-y)

		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, cropped, &jpeg.Options{Quality: webScreenshotQuality}); err != nil {
			return nil, err
		}
		slices = append(slices, buf.Bytes())
		y = bottom
	}

	return slices, nil
}

func cropImage(src image.Image, x, y, width, height int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(dst, dst.Bounds(), src, image.Point{X: x, Y: y}, draw.Src)
	return dst
}

// handleScreenshotMessageCommand は「ページをスクリーンショット」コンテキストメニューを処理する。
func (b *bot) handleScreenshotMessageCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	message, err := resolveTargetMessage(s, i, data)
	if err != nil {
		log.Printf("メッセージの取得に失敗: %v", err)
		respond(s, i, fmt.Sprintf("メッセージの取得に失敗しました: %v", err), true)
		return
	}

	urls := uniqueStrings(extractURLs(collectMessageText(message)))
	if len(urls) == 0 {
		respond(s, i, "このメッセージにはURLが含まれていません。", true)
		return
	}

	// ephemeral=False で応答（全員に見える）
	if err := respond(s, i, fmt.Sprintf("%d個のURLをスクリーンショット中...", len(urls)), false); err != nil {
		return
	}

	for _, url := range urls {
		if err := b.screenshotURL(s, i.ChannelID, url); err != nil {
			log.Printf("スクリーンショット送信エラー (%s): %v", url, err)
			if _, sendErr := s.ChannelMessageSend(i.ChannelID, fmt.Sprintf("%s のスクリーンショットに失敗しました: %v", url, err)); sendErr != nil {
				log.Printf("エラーメッセージの送信に失敗: %v", sendErr)
			}
		}
	}

	editOriginalResponse(s, i, fmt.Sprintf("%d個のURLのスクリーンショットが完了しました。", len(urls)))
}

// screenshotURL は 1 つの URL を撮影してチャンネルに送信する。
func (b *bot) screenshotURL(s *discordgo.Session, channelID, url string) error {
	slices, err := b.screenshots.takeRollingScreenshot(url)
	if err != nil {
		return err
	}
	total := len(slices)

	// タイトルEmbed
	if _, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{
			Title:       url,
			URL:         url,
			Description: fmt.Sprintf("%d枚に分割", total),
			Color:       colorGreen,
		}},
	}); err != nil {
		return err
	}

	// 10枚ずつ送信
	for start := 0; start < total; start += filesPerMessage {
		end := min(start+filesPerMessage, total)
		chunk := slices[start:end]

		files := make([]*discordgo.File, 0, len(chunk))
		for j, data := range chunk {
			files = append(files, &discordgo.File{
				Name:        fmt.Sprintf("page_%d.jpg", start+j+1),
				ContentType: "image/jpeg",
				Reader:      bytes.NewReader(data),
			})
		}

		content := fmt.Sprintf("%d ~ %d / %d", start+1, end, total)
		if _, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
			Content: content,
			Files:   files,
		}); err != nil {
			return err
		}
	}
	return nil
}
