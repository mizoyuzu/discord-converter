package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/mizoyuzu/discord-converter/mylib"
)

const (
	contentTypePDF          = "application/pdf"
	contentTypeMSExcel      = "application/vnd.ms-excel"
	contentTypeXLSX         = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	contentTypeMSWord       = "application/msword"
	contentTypeDOCX         = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	contentTypeMSPowerPoint = "application/vnd.ms-powerpoint"
	contentTypePPTX         = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

	colorBlue  = 0x3498DB
	colorGreen = 0x2ECC71

	filesPerMessage = 10
)

// supportedContentTypes は変換に対応している MIME タイプの一覧。
var supportedContentTypes = []string{
	contentTypePDF,
	contentTypeMSExcel,
	contentTypeXLSX,
	contentTypeMSWord,
	contentTypeDOCX,
	contentTypeMSPowerPoint,
	contentTypePPTX,
}

func isSupportedContentType(contentType string) bool {
	for _, t := range supportedContentTypes {
		if t == contentType {
			return true
		}
	}
	return false
}

func supportedAttachments(attachments []*discordgo.MessageAttachment) []*discordgo.MessageAttachment {
	var supported []*discordgo.MessageAttachment
	for _, att := range attachments {
		if isSupportedContentType(att.ContentType) {
			supported = append(supported, att)
		}
	}
	return supported
}

// onMessageCreate は添付ファイル付きメッセージを監視して自動変換する。
func (b *bot) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author == nil || m.Author.Bot {
		return
	}
	if len(m.Attachments) == 0 {
		return
	}

	// テキストチャンネルのみ対応（スレッドやDMは除外）
	if !isGuildTextChannel(s, m.ChannelID) {
		return
	}

	attachments := supportedAttachments(m.Attachments)
	if len(attachments) == 0 {
		return
	}

	names := make([]string, len(attachments))
	for i, att := range attachments {
		names[i] = att.Filename
	}
	log.Printf("ファイル検出: %d個 - %v", len(attachments), names)

	threadID, err := b.getOrCreateThread(s, m, attachments[0].Filename)
	if err != nil {
		log.Printf("スレッド作成エラー: %v", err)
	}
	if threadID == "" {
		log.Println("スレッド作成失敗、元のチャンネルに送信します")
		threadID = m.ChannelID
	}

	for _, att := range attachments {
		images, err := b.convertAttachment(att)
		if err == nil {
			err = b.sendImagesToChannel(s, threadID, att, images)
		}
		if err != nil {
			log.Printf("変換エラー (%s): %v", att.Filename, err)
			if _, sendErr := s.ChannelMessageSend(threadID, fmt.Sprintf("%s の変換中にエラーが発生しました: %v", att.Filename, err)); sendErr != nil {
				log.Printf("エラーメッセージの送信に失敗: %v", sendErr)
			}
		}
	}
}

func isGuildTextChannel(s *discordgo.Session, channelID string) bool {
	if ch, err := s.State.Channel(channelID); err == nil {
		return ch.Type == discordgo.ChannelTypeGuildText
	}
	ch, err := s.Channel(channelID)
	if err != nil {
		return false
	}
	return ch.Type == discordgo.ChannelTypeGuildText
}

// getOrCreateThread はメッセージのスレッドを取得または作成し、チャンネル ID を返す。
func (b *bot) getOrCreateThread(s *discordgo.Session, m *discordgo.MessageCreate, name string) (string, error) {
	if m.Thread != nil {
		return m.Thread.ID, nil
	}
	thread, err := s.MessageThreadStartComplex(m.ChannelID, m.ID, &discordgo.ThreadStart{
		Name:                truncateRunes(name, 100),
		AutoArchiveDuration: 1440,
	})
	if err != nil {
		return "", err
	}
	return thread.ID, nil
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

// convertAttachment は添付ファイルを画像リストに変換する。
func (b *bot) convertAttachment(att *discordgo.MessageAttachment) ([][]byte, error) {
	// PDFの場合
	if att.ContentType == contentTypePDF {
		data, err := b.downloadAttachment(att)
		if err != nil {
			return nil, err
		}
		return convertPDFBytes(data)
	}

	// Officeファイルの場合
	if !isSupportedContentType(att.ContentType) {
		return nil, nil
	}

	data, err := b.downloadAttachment(att)
	if err != nil {
		return nil, err
	}
	localName := filepath.Base(att.Filename)
	if err := os.WriteFile(localName, data, 0o644); err != nil {
		return nil, err
	}

	converter := mylib.NewPDFConverter(localName, ".")
	converter.Start()

	pdfFilename := strings.TrimSuffix(localName, filepath.Ext(localName)) + ".pdf"

	var images [][]byte
	images, err = convertPDFFile(pdfFilename)
	if err != nil {
		log.Printf("変換エラー: %v", err)
		images = nil
	}

	// お掃除
	if _, statErr := os.Stat(localName); statErr == nil {
		os.Remove(localName)
	}
	if _, statErr := os.Stat(pdfFilename); statErr == nil {
		os.Remove(pdfFilename)
	}

	return images, nil
}

func (b *bot) downloadAttachment(att *discordgo.MessageAttachment) ([]byte, error) {
	resp, err := b.client.Get(att.URL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ダウンロードに失敗しました: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// convertPDFBytes は PDF のバイト列をページごとの JPEG 画像に変換する。
func convertPDFBytes(data []byte) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "pdf-convert-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	pdfPath := filepath.Join(dir, "input.pdf")
	if err := os.WriteFile(pdfPath, data, 0o644); err != nil {
		return nil, err
	}
	return convertPDFFile(pdfPath)
}

// convertPDFFile は PDF ファイルをページごとの JPEG 画像に変換する。
func convertPDFFile(pdfPath string) ([][]byte, error) {
	outDir, err := os.MkdirTemp("", "pdf-pages-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(outDir)

	prefix := filepath.Join(outDir, "page")
	cmd := exec.Command("pdftoppm", "-jpeg", "-r", "200", pdfPath, prefix)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	files, err := filepath.Glob(prefix + "-*.jpg")
	if err != nil {
		return nil, err
	}
	sortPageFiles(files)

	images := make([][]byte, 0, len(files))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		images = append(images, data)
	}
	return images, nil
}

// sortPageFiles は pdftoppm の出力ファイルをページ番号の昇順に並べる。
func sortPageFiles(files []string) {
	sort.SliceStable(files, func(i, j int) bool {
		return pdfPageNumber(files[i]) < pdfPageNumber(files[j])
	})
}

// pdfPageNumber は "page-12.jpg" のような出力ファイル名からページ番号を取り出す。
func pdfPageNumber(path string) int {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	idx := strings.LastIndex(base, "-")
	if idx < 0 {
		return 0
	}
	n, err := strconv.Atoi(base[idx+1:])
	if err != nil {
		return 0
	}
	return n
}

// sendImagesToChannel は画像を 10 枚ずつチャンネル/スレッドに送信する。
func (b *bot) sendImagesToChannel(s *discordgo.Session, channelID string, att *discordgo.MessageAttachment, images [][]byte) error {
	if len(images) == 0 {
		_, err := s.ChannelMessageSend(channelID, fmt.Sprintf("%s の変換に失敗しました。", att.Filename))
		return err
	}

	if _, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{
			Title: att.Filename,
			Color: colorBlue,
		}},
	}); err != nil {
		return err
	}

	totalCount := 1
	for start := 0; start < len(images); start += filesPerMessage {
		end := min(start+filesPerMessage, len(images))
		chunk := images[start:end]

		files := make([]*discordgo.File, 0, len(chunk))
		for _, data := range chunk {
			files = append(files, &discordgo.File{
				Name:        fmt.Sprintf("image_%d.jpg", totalCount),
				ContentType: "image/jpeg",
				Reader:      bytes.NewReader(data),
			})
			totalCount++
		}

		content := fmt.Sprintf("%d ~ %dページ", totalCount-len(files), totalCount-1)
		if _, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
			Content: content,
			Files:   files,
		}); err != nil {
			return err
		}
	}
	return nil
}

// handleConvertSlashCommand は /convert スラッシュコマンドを処理する。
func (b *bot) handleConvertSlashCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	att := resolveAttachmentOption(data)
	if att == nil {
		respond(s, i, "ファイルの取得に失敗しました。", true)
		return
	}

	if !isSupportedContentType(att.ContentType) {
		respond(s, i, fmt.Sprintf(
			"このファイル形式には対応していません: %s\n"+
				"対応形式: PDF, Excel (.xls, .xlsx), Word (.doc, .docx), PowerPoint (.ppt, .pptx)",
			att.ContentType,
		), true)
		return
	}

	// まず応答を返す（3秒以内に応答しないとタイムアウトする）
	if err := respond(s, i, fmt.Sprintf("**%s** を変換中...", att.Filename), false); err != nil {
		return
	}

	images, err := b.convertAttachment(att)
	if err != nil {
		log.Printf("変換エラー: %v", err)
		editOriginalResponse(s, i, fmt.Sprintf("エラーが発生しました: %v", err))
		return
	}

	if len(images) == 0 {
		editOriginalResponse(s, i, fmt.Sprintf("**%s** の変換に失敗しました。", att.Filename))
		return
	}

	if err := b.sendImagesToChannel(s, i.ChannelID, att, images); err != nil {
		log.Printf("変換エラー: %v", err)
		editOriginalResponse(s, i, fmt.Sprintf("エラーが発生しました: %v", err))
		return
	}

	editOriginalResponse(s, i, fmt.Sprintf("**%s** の変換が完了しました。", att.Filename))
}

// handleConvertMessageCommand は「ファイルを画像化」コンテキストメニューを処理する。
func (b *bot) handleConvertMessageCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	log.Printf("App呼び出し: message.id=%s", data.TargetID)

	message, err := resolveTargetMessage(s, i, data)
	if err != nil {
		log.Printf("App: attachments取得エラー: %v", err)
		respond(s, i, fmt.Sprintf("メッセージの取得に失敗しました: %v", err), true)
		return
	}

	log.Printf("App: attachments = %d", len(message.Attachments))
	if len(message.Attachments) == 0 {
		respond(s, i, "このメッセージには添付ファイルがありません。", true)
		return
	}

	attachments := make([]*discordgo.MessageAttachment, 0, len(message.Attachments))
	for _, att := range message.Attachments {
		log.Printf("App: ファイル %s, content_type=%s", att.Filename, att.ContentType)
		if isSupportedContentType(att.ContentType) {
			attachments = append(attachments, att)
		}
	}

	if len(attachments) == 0 {
		respond(s, i, "このメッセージには対応しているファイルがありません。\n"+
			"対応形式: PDF, Excel (.xls, .xlsx), Word (.doc, .docx), PowerPoint (.ppt, .pptx)", true)
		return
	}

	// まず応答を返す（3秒以内に応答しないとタイムアウトする）
	if err := respond(s, i, fmt.Sprintf("%d個のファイルを変換中...", len(attachments)), true); err != nil {
		return
	}

	for _, att := range attachments {
		log.Printf("App: 変換開始 - %s", att.Filename)
		images, err := b.convertAttachment(att)
		if err != nil {
			log.Printf("App変換エラー: %v", err)
			editOriginalResponse(s, i, fmt.Sprintf("エラーが発生しました: %v", err))
			return
		}
		log.Printf("App: 変換完了 - %dページ", len(images))

		if err := b.sendImagesToChannel(s, i.ChannelID, att, images); err != nil {
			log.Printf("App変換エラー: %v", err)
			editOriginalResponse(s, i, fmt.Sprintf("エラーが発生しました: %v", err))
			return
		}
		log.Printf("App: 送信完了 - %s", att.Filename)
	}

	editOriginalResponse(s, i, fmt.Sprintf("%d個のファイルの変換が完了しました。", len(attachments)))
}
