package textbookpdf

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tools(t *testing.T, info, text, render, ocr string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"pdfinfo": info, "pdftotext": text, "pdftoppm": render, "tesseract": ocr} {
		if body != "" {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("PATH", dir)
	return dir
}
func fixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "中文 book $(never-run).pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7\nfixture only\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestInspectBoundaries(t *testing.T) {
	tools(t, "printf 'Pages: 4\\nEncrypted: no\\n'", "", "", "")
	path := fixture(t)
	info, err := Inspect(context.Background(), path)
	if err != nil || info.Pages != 4 {
		t.Fatalf("%+v %v", info, err)
	}
	for name, body := range map[string]string{"encrypted": "printf 'Pages: 4\\nEncrypted: yes (print:yes)\\n'", "too-many": "printf 'Pages: 201\\nEncrypted: no\\n'", "zero": "printf 'Pages: 0\\n'", "not-pdf": "printf 'No Pages\\n'"} {
		t.Run(name, func(t *testing.T) {
			tools(t, body, "", "", "")
			if _, e := Inspect(context.Background(), path); e == nil {
				t.Fatal("accepted", name)
			}
		})
	}
	if err := os.WriteFile(path, []byte("an HTML error page, not a PDF"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), path); err == nil {
		t.Fatal("accepted non-PDF")
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Truncate(MaxBytes + 1)
	_ = f.Close()
	if _, err := Inspect(context.Background(), path); err == nil {
		t.Fatal("accepted oversized file")
	}
}
func TestMissingToolsAndCancellation(t *testing.T) {
	tools(t, "", "", "", "")
	if _, err := Inspect(context.Background(), fixture(t)); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	tools(t, "exec /bin/sleep 20", "", "", "")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := Inspect(ctx, fixture(t)); err == nil {
		t.Fatal("expected cancellation")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("child exceeded deadline")
	}
}
func TestSelectedTextAndRange(t *testing.T) {
	tools(t, "printf 'Pages: 8\\nEncrypted: no\\n'", "printf '小猫看见了红花。\\n小朋友一起读书。'", "exit 9", "exit 9")
	path := fixture(t)
	result, err := Extract(context.Background(), path, 2, 3)
	if err != nil || result.Method != "pdf_text" || !strings.Contains(result.Text, "红花") {
		t.Fatalf("%+v %v", result, err)
	}
	for _, r := range [][2]int{{0, 1}, {2, 1}, {1, 6}, {7, 9}} {
		if _, err := Extract(context.Background(), path, r[0], r[1]); err == nil {
			t.Fatal("accepted invalid range", r)
		}
	}
}
func TestScannedPagesAndManualFallback(t *testing.T) {
	render := "for last do :; done\nprintf 'fake fixture image' > \"$last.png\""
	ocr := "if [ \"$1\" = '--list-langs' ]; then printf 'List of available languages:\\nchi_sim\\n'; else printf '小猫在花园里看见红花。'; fi"
	tools(t, "printf 'Pages: 3\\nEncrypted: no\\n'", "printf '1'", render, ocr)
	if !Capabilities()["ocr"] {
		t.Fatal("Chinese language capability missing")
	}
	r, err := Extract(context.Background(), fixture(t), 1, 2)
	if err != nil || r.Method != "ocr" || !strings.Contains(r.Warning, "错字") || strings.Count(r.Text, "小猫") != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	tools(t, "printf 'Pages: 3\\n'", "printf '1'", "", "")
	r, err = Extract(context.Background(), fixture(t), 1, 1)
	if err != nil || r.Method != "manual_required" || r.Warning == "" {
		t.Fatalf("%+v %v", r, err)
	}
}
func TestBoundedOutputAndSanitization(t *testing.T) {
	output := &boundedOutput{limit: 7}
	n, e := output.Write([]byte("1234567890123"))
	if e != nil || n != 13 || output.String() != "1234567" {
		t.Fatal(output.String(), n, e)
	}
	text := cleanText("\x00小猫\f花园\x1b\n")
	if text != "小猫\n\n花园" {
		t.Fatal(text)
	}
	if len([]rune(cleanText(strings.Repeat("猫", 20000)))) != 10000 {
		t.Fatal("text output exceeded bound")
	}
	if meaningfulText("(cid:423) (cid:626)") {
		t.Fatal("garbled text treated as valid")
	}
}

// Opt-in integration with installed Poppler + Chinese Tesseract. Fixtures are
// original QA text and an image-only scan, never a downloaded textbook.
func TestInstalledToolsWithSyntheticPDFs(t *testing.T) {
	dir := os.Getenv("LX04_TEXTBOOK_PDF_FIXTURES")
	if dir == "" {
		t.Skip("set fixture directory to run installed-tool integration")
	}
	caps := Capabilities()
	if !caps["pdf_import"] || !caps["text_extraction"] || !caps["ocr"] {
		t.Fatal("required installed tools unavailable", caps)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	info, err := Inspect(ctx, filepath.Join(dir, "synthetic-chinese-text.pdf"))
	if err != nil || info.Pages != 3 {
		t.Fatalf("text PDF: %+v %v", info, err)
	}
	text, err := Extract(ctx, filepath.Join(dir, "synthetic-chinese-text.pdf"), 2, 2)
	if err != nil || text.Method != "pdf_text" || !strings.Contains(text.Text, "小猫") || strings.Contains(text.Text, "第二课") {
		t.Fatalf("selected text extraction: method=%s error=%v", text.Method, err)
	}
	scan, err := Extract(ctx, filepath.Join(dir, "synthetic-chinese-scan.pdf"), 1, 1)
	if err != nil || scan.Method != "ocr" || !strings.Contains(scan.Text, "红花") {
		t.Fatalf("local Chinese scan OCR: method=%s error=%v", scan.Method, err)
	}
	t.Log("Verified real PDF page count, selected Chinese text layer and local Chinese image-only OCR")
}
