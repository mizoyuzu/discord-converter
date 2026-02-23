package main

import (
	"log"

	"github.com/bwmarrin/discordgo"
)

const (
	convertCommandName           = "convert"
	convertMessageCommandName    = "ファイルを画像化"
	screenshotMessageCommandName = "ページをスクリーンショット"
)

// onInteractionCreate はアプリケーションコマンドのインタラクションを振り分ける。
func (b *bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	data := i.ApplicationCommandData()
	switch data.CommandType {
	case discordgo.MessageApplicationCommand:
		switch data.Name {
		case convertMessageCommandName:
			b.handleConvertMessageCommand(s, i)
		case screenshotMessageCommandName:
			b.handleScreenshotMessageCommand(s, i)
		}
	case discordgo.ChatApplicationCommand:
		if data.Name == convertCommandName {
			b.handleConvertSlashCommand(s, i)
		}
	}
}

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, content string, ephemeral bool) error {
	data := &discordgo.InteractionResponseData{Content: content}
	if ephemeral {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	})
	if err != nil {
		log.Printf("インタラクション応答エラー: %v", err)
	}
	return err
}

func editOriginalResponse(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	if _, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &content}); err != nil {
		log.Printf("応答の編集に失敗: %v", err)
	}
}

// resolveAttachmentOption はスラッシュコマンドの file オプションから添付ファイルを取得する。
func resolveAttachmentOption(data discordgo.ApplicationCommandInteractionData) *discordgo.MessageAttachment {
	if data.Resolved == nil {
		return nil
	}
	for _, opt := range data.Options {
		if opt.Name != "file" || opt.Type != discordgo.ApplicationCommandOptionAttachment {
			continue
		}
		id, ok := opt.Value.(string)
		if !ok {
			return nil
		}
		if att, ok := data.Resolved.Attachments[id]; ok {
			return att
		}
	}
	return nil
}

// resolveTargetMessage はコンテキストメニューの対象メッセージを取得する。
func resolveTargetMessage(s *discordgo.Session, i *discordgo.InteractionCreate, data discordgo.ApplicationCommandInteractionData) (*discordgo.Message, error) {
	if data.Resolved != nil {
		if message, ok := data.Resolved.Messages[data.TargetID]; ok {
			return message, nil
		}
	}
	if i.Message != nil {
		return i.Message, nil
	}
	return s.ChannelMessage(i.ChannelID, data.TargetID)
}
