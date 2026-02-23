// Package mylib は LibreOffice を使った Office 文書の PDF 変換を提供する。
package mylib

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// DefaultUserProfile は LibreOffice のデフォルトユーザープロファイルのパス。
var DefaultUserProfile = os.Getenv("HOME") + "/.config/libreoffice/4/user"

// PDFConverter は Office 文書を PDF に変換する。
type PDFConverter struct {
	FileIn      string // 変換対象のOffice文書
	FileOut     string // 変換されたPDF文書の格納ディレクトリ
	TimeoutSec  int    // 変換のタイムアウトリミット
	UserProfile string // 使用するユーザープロファイル（空ならデフォルト）
}

// NewPDFConverter はデフォルト設定（タイムアウト30秒）の PDFConverter を返す。
func NewPDFConverter(fileIn, fileOut string) *PDFConverter {
	return &PDFConverter{
		FileIn:     fileIn,
		FileOut:    fileOut,
		TimeoutSec: 30,
	}
}

// Start は LibreOffice を実行して PDF への変換を行う。
// 戻り値は終了コードで、正常終了は 0、失敗は -1、タイムアウトは -2。
func (c *PDFConverter) Start() int {
	if c.UserProfile != "" {
		if _, err := os.Stat(c.UserProfile); errors.Is(err, os.ErrNotExist) {
			if err := copyTree(DefaultUserProfile, c.UserProfile); err != nil {
				log.Printf("ユーザープロファイルのコピーに失敗: %v", err)
			}
		}
	}

	args := []string{
		"libreoffice",
		"--headless",
		"--language=ja",
		`--infilter=",,64"`,
		"--convert-to",
		"pdf",
		c.FileIn,
		"--outdir",
		c.FileOut,
	}
	if c.UserProfile != "" {
		args = append(args, "-env:UserInstallation=file://"+c.UserProfile)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(c.TimeoutSec)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	out, err := cmd.CombinedOutput()

	rc := 0
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		rc = -2
	case err != nil:
		rc = -1
	}
	if len(out) > 0 {
		log.Print(string(out))
	}

	c.Stop()
	return rc
}

// Stop は変換時に生成された一時ファイルを削除する。
func (c *PDFConverter) Stop() {
	matches, err := filepath.Glob(filepath.Join(c.FileOut, "*.tmp"))
	if err != nil {
		log.Printf("一時ファイルの検索に失敗: %v", err)
	}
	for _, f := range matches {
		if err := os.Remove(f); err != nil {
			log.Printf("一時ファイルの削除に失敗: %v", err)
		}
	}
	log.Print("soffice finished")
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
