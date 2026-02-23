package main

import (
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestIsSupportedContentType(t *testing.T) {
	supported := []string{
		"application/pdf",
		"application/vnd.ms-excel",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/msword",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.ms-powerpoint",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation",
	}
	for _, ct := range supported {
		if !isSupportedContentType(ct) {
			t.Errorf("isSupportedContentType(%q) = false, want true", ct)
		}
	}

	unsupported := []string{
		"",
		"image/png",
		"text/plain",
		"application/zip",
	}
	for _, ct := range unsupported {
		if isSupportedContentType(ct) {
			t.Errorf("isSupportedContentType(%q) = true, want false", ct)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"short", 100, "short"},
		{"ちょうど", 4, "ちょうど"},
		{"日本語のファイル名.pdf", 5, "日本語のフ"},
		{"abc", 0, ""},
	}
	for _, tt := range tests {
		if got := truncateRunes(tt.in, tt.max); got != tt.want {
			t.Errorf("truncateRunes(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

func TestPdfPageNumber(t *testing.T) {
	tests := []struct {
		path string
		want int
	}{
		{"/tmp/page-1.jpg", 1},
		{"/tmp/page-01.jpg", 1},
		{"/tmp/page-12.jpg", 12},
		{"/tmp/output-003.jpg", 3},
		{"/tmp/notanumber.jpg", 0},
		{"/tmp/weird-name-abc.jpg", 0},
	}
	for _, tt := range tests {
		if got := pdfPageNumber(tt.path); got != tt.want {
			t.Errorf("pdfPageNumber(%q) = %d, want %d", tt.path, got, tt.want)
		}
	}
}

func TestSortPageFiles(t *testing.T) {
	files := []string{
		"/tmp/page-10.jpg",
		"/tmp/page-2.jpg",
		"/tmp/page-1.jpg",
	}
	sortPageFiles(files)
	want := []string{
		"/tmp/page-1.jpg",
		"/tmp/page-2.jpg",
		"/tmp/page-10.jpg",
	}
	for i := range want {
		if files[i] != want[i] {
			t.Fatalf("sortPageFiles() = %v, want %v", files, want)
		}
	}
}

func TestResolveAttachmentOption(t *testing.T) {
	data := discordgo.ApplicationCommandInteractionData{
		Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{
				Name:  "file",
				Type:  discordgo.ApplicationCommandOptionAttachment,
				Value: "12345",
			},
		},
		Resolved: &discordgo.ApplicationCommandInteractionDataResolved{
			Attachments: map[string]*discordgo.MessageAttachment{
				"12345": {ID: "12345", Filename: "document.pdf"},
			},
		},
	}

	att := resolveAttachmentOption(data)
	if att == nil {
		t.Fatal("resolveAttachmentOption() = nil, want attachment")
	}
	if att.Filename != "document.pdf" {
		t.Errorf("Filename = %q, want %q", att.Filename, "document.pdf")
	}
}

func TestResolveAttachmentOptionMissing(t *testing.T) {
	if att := resolveAttachmentOption(discordgo.ApplicationCommandInteractionData{}); att != nil {
		t.Errorf("resolveAttachmentOption() = %v, want nil", att)
	}

	data := discordgo.ApplicationCommandInteractionData{
		Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{Name: "other", Type: discordgo.ApplicationCommandOptionString, Value: "x"},
		},
		Resolved: &discordgo.ApplicationCommandInteractionDataResolved{},
	}
	if att := resolveAttachmentOption(data); att != nil {
		t.Errorf("resolveAttachmentOption() = %v, want nil", att)
	}
}
