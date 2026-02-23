package main

import (
	"reflect"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestExtractURLs(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "空文字",
			text: "",
			want: nil,
		},
		{
			name: "単純なURL",
			text: "こんにちは https://example.com/path?q=1 です",
			want: []string{"https://example.com/path?q=1"},
		},
		{
			name: "括弧で囲まれたURL",
			text: "(https://example.com/a) と https://example.org/b.",
			want: []string{"https://example.com/a", "https://example.org/b."},
		},
		{
			name: "山括弧で囲まれたURL",
			text: "<https://example.com/x>",
			want: []string{"https://example.com/x"},
		},
		{
			name: "httpスキーム",
			text: "http://example.com/ http://example.jp/",
			want: []string{"http://example.com/", "http://example.jp/"},
		},
		{
			name: "全角スペース区切り",
			text: "https://example.com/a　https://example.org/b",
			want: []string{"https://example.com/a", "https://example.org/b"},
		},
		{
			name: "URLなし",
			text: "URLは含まれていません。",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractURLs(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("extractURLs(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestUniqueStrings(t *testing.T) {
	got := uniqueStrings([]string{"b", "a", "b", "c", "a"})
	want := []string{"b", "a", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("uniqueStrings() = %v, want %v", got, want)
	}
}

func TestCollectMessageText(t *testing.T) {
	message := &discordgo.Message{
		Content: "本文 https://example.com/1",
		Embeds: []*discordgo.MessageEmbed{
			{URL: "https://example.com/embed", Description: "説明"},
			{Title: "タイトルのみ"},
		},
	}
	want := "本文 https://example.com/1 https://example.com/embed 説明"
	if got := collectMessageText(message); got != want {
		t.Errorf("collectMessageText() = %q, want %q", got, want)
	}

	if got := collectMessageText(&discordgo.Message{}); got != "" {
		t.Errorf("collectMessageText(empty) = %q, want \"\"", got)
	}
}

func TestIsCloudflareErrorTitle(t *testing.T) {
	tests := []struct {
		title string
		want  bool
	}{
		{"Cloudflare - Attention Required", true},
		{"CLOUDFLARE ERROR 1020", true},
		{"Just a moment...", false},
		{"Cloudflare", false},
		{"Example Domain", false},
		{"Cloudflare - Just a moment...", true},
	}
	for _, tt := range tests {
		if got := isCloudflareErrorTitle(tt.title); got != tt.want {
			t.Errorf("isCloudflareErrorTitle(%q) = %v, want %v", tt.title, got, tt.want)
		}
	}
}

func TestComputeSliceHeight(t *testing.T) {
	tests := []struct {
		imageHeight int
		fullHeight  int
		want        int
	}{
		{24000, 16000, 2400},
		{16000, 16000, 1600},
		{15000, 16000, 1500},
		{15, 16000, 1},
		{0, 0, 1600},
		{0, 16000, 1},
	}
	for _, tt := range tests {
		if got := computeSliceHeight(tt.imageHeight, tt.fullHeight); got != tt.want {
			t.Errorf("computeSliceHeight(%d, %d) = %d, want %d", tt.imageHeight, tt.fullHeight, got, tt.want)
		}
	}
}
