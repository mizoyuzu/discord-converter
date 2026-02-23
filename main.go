package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
)

// bot は Discord ハンドラ間で共有する状態を保持する。
type bot struct {
	screenshots *screenshotService
	client      *http.Client
}

func newBot() *bot {
	return &bot{
		screenshots: &screenshotService{},
		client:      &http.Client{Timeout: 5 * time.Minute},
	}
}

var applicationCommands = []*discordgo.ApplicationCommand{
	{
		Name:        "convert",
		Description: "添付ファイルを画像に変換します",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionAttachment,
				Name:        "file",
				Description: "変換するファイル（PDF, Excel, Word, PowerPoint）",
				Required:    true,
			},
		},
	},
	{
		Name: "ファイルを画像化",
		Type: discordgo.MessageApplicationCommand,
	},
	{
		Name: "ページをスクリーンショット",
		Type: discordgo.MessageApplicationCommand,
	},
}

func main() {
	// バッファリングを無効化してログを即座に表示
	log.SetOutput(os.Stdout)
	log.SetFlags(log.LstdFlags)

	// Tokenは環境変数から取得します
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Println("エラー: 環境変数 DISCORD_TOKEN が設定されていません。")
		return
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Discordクライアントの作成に失敗: %v", err)
	}

	// インテントの設定（メッセージ内容の取得権限が必要）
	session.Identify.Intents = discordgo.IntentsGuilds |
		discordgo.IntentsGuildMessages |
		discordgo.IntentsGuildMessageReactions |
		discordgo.IntentsGuildMessageTyping |
		discordgo.IntentsDirectMessages |
		discordgo.IntentsDirectMessageReactions |
		discordgo.IntentsDirectMessageTyping |
		discordgo.IntentsMessageContent

	b := newBot()
	session.AddHandler(b.onReady)
	session.AddHandler(b.onMessageCreate)
	session.AddHandler(b.onInteractionCreate)

	// Playwrightブラウザを起動
	if err := b.screenshots.start(); err != nil {
		log.Fatalf("%v", err)
	}

	if err := session.Open(); err != nil {
		b.screenshots.stop()
		log.Fatalf("Discordへの接続に失敗: %v", err)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("シャットダウンします...")
	b.screenshots.stop()
	if err := session.Close(); err != nil {
		log.Printf("Discordからの切断に失敗: %v", err)
	}
}

// onReady はログイン完了時にスラッシュコマンドを同期する。
func (b *bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	if r.User != nil {
		log.Printf("Logged in as %s", r.User.String())
	}

	appID := ""
	if r.Application != nil {
		appID = r.Application.ID
	}
	if appID == "" && s.State != nil && s.State.User != nil {
		appID = s.State.User.ID
	}

	synced, err := s.ApplicationCommandBulkOverwrite(appID, "", applicationCommands)
	if err != nil {
		log.Printf("スラッシュコマンドの同期に失敗: %v", err)
		return
	}
	log.Printf("スラッシュコマンドを%d個同期しました", len(synced))
}
