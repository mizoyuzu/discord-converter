package mylib

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStopRemovesTmpFiles(t *testing.T) {
	dir := t.TempDir()

	tmpFile := filepath.Join(dir, "keep.tmp")
	pdfFile := filepath.Join(dir, "output.pdf")
	if err := os.WriteFile(tmpFile, []byte("tmp"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdfFile, []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}

	converter := &PDFConverter{FileOut: dir}
	converter.Stop()

	if _, err := os.Stat(tmpFile); !os.IsNotExist(err) {
		t.Errorf("Stop() did not remove %s", tmpFile)
	}
	if _, err := os.Stat(pdfFile); err != nil {
		t.Errorf("Stop() removed non-tmp file %s: %v", pdfFile, err)
	}
}

func TestNewPDFConverterDefaults(t *testing.T) {
	converter := NewPDFConverter("input.docx", ".")
	if converter.FileIn != "input.docx" {
		t.Errorf("FileIn = %q, want %q", converter.FileIn, "input.docx")
	}
	if converter.FileOut != "." {
		t.Errorf("FileOut = %q, want %q", converter.FileOut, ".")
	}
	if converter.TimeoutSec != 30 {
		t.Errorf("TimeoutSec = %d, want 30", converter.TimeoutSec)
	}
}
