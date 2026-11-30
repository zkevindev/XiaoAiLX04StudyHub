// Package textbookpdf inspects and extracts selected pages locally. It never
// downloads a source URL or sends PDF contents to an external OCR service.
package textbookpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const MaxBytes int64 = 50 << 20
const MaxPages = 200
const MaxExtractPages = 5

var ErrUnavailable = errors.New("PDF 解析工具尚未配置")
var pagesPattern = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)
var encryptedPattern = regexp.MustCompile(`(?mi)^Encrypted:\s+yes\b`)

type Info struct {
	Pages int `json:"pages"`
}
type Extraction struct {
	Text    string `json:"text"`
	Method  string `json:"method"`
	Warning string `json:"warning"`
}

type boundedOutput struct {
	bytes.Buffer
	limit int
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	size := len(p)
	if remain := b.limit - b.Len(); remain > 0 {
		if len(p) > remain {
			p = p[:remain]
		}
		_, _ = b.Buffer.Write(p)
	}
	return size, nil
}
func run(ctx context.Context, duration time.Duration, name string, limit int, args ...string) (string, error) {
	tool, err := exec.LookPath(name)
	if err != nil {
		return "", ErrUnavailable
	}
	child, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	cmd := exec.CommandContext(child, tool, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	output := &boundedOutput{limit: limit}
	stderr := &boundedOutput{limit: 2048}
	cmd.Stdout = output
	cmd.Stderr = stderr
	if err = cmd.Run(); err != nil {
		if child.Err() != nil {
			return "", fmt.Errorf("解析超时或已取消: %w", child.Err())
		}
		return "", fmt.Errorf("%s 无法解析该文件", name)
	}
	return output.String(), nil
}

func Inspect(ctx context.Context, path string) (Info, error) {
	var out Info
	stat, err := os.Stat(path)
	if err != nil {
		return out, err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 || stat.Size() > MaxBytes {
		return out, fmt.Errorf("请选择不超过 50 MB 的单册 PDF")
	}
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	header := make([]byte, 1024)
	n, _ := io.ReadFull(f, header)
	_ = f.Close()
	if !bytes.HasPrefix(header[:n], []byte("%PDF-")) {
		return out, fmt.Errorf("文件不是有效 PDF")
	}
	info, err := run(ctx, 15*time.Second, "pdfinfo", 32768, path)
	if err != nil {
		return out, err
	}
	if encryptedPattern.MatchString(info) {
		return out, fmt.Errorf("暂不支持加密 PDF，请导入可直接阅读的版本")
	}
	match := pagesPattern.FindStringSubmatch(info)
	if len(match) != 2 {
		return out, fmt.Errorf("无法读取 PDF 页数")
	}
	out.Pages, _ = strconv.Atoi(match[1])
	if out.Pages < 1 || out.Pages > MaxPages {
		return Info{}, fmt.Errorf("单册 PDF 页数需为 1 至 %d 页", MaxPages)
	}
	return out, nil
}

func Capabilities() map[string]bool {
	_, info := exec.LookPath("pdfinfo")
	_, text := exec.LookPath("pdftotext")
	_, render := exec.LookPath("pdftoppm")
	_, ocr := exec.LookPath("tesseract")
	chinese := false
	if ocr == nil {
		langs, err := run(context.Background(), 3*time.Second, "tesseract", 8192, "--list-langs")
		chinese = err == nil && regexp.MustCompile(`(?m)^chi_sim\s*$`).MatchString(langs)
	}
	return map[string]bool{"pdf_import": info == nil, "text_extraction": text == nil, "ocr": render == nil && ocr == nil && chinese}
}

func cleanText(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = strings.ReplaceAll(text, "\f", "\n\n")
	var out strings.Builder
	count := 0
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			continue
		}
		if count >= 10000 {
			break
		}
		out.WriteRune(r)
		count++
	}
	return strings.TrimSpace(out.String())
}
func meaningfulText(text string) bool {
	if strings.Contains(text, "(cid:") {
		return false
	}
	han := 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	// This import flow is Chinese: a Latin-only watermark/header can coexist
	// with an unextracted image of the actual lesson. Try OCR in that case.
	return han >= 2
}

func Extract(ctx context.Context, path string, start, end int) (Extraction, error) {
	ctx, cancel := context.WithTimeout(ctx, 80*time.Second)
	defer cancel()
	out := Extraction{Method: "manual_required", Warning: "未能提取可用文字，请手动填写课文并核对生字、拼音。"}
	info, err := Inspect(ctx, path)
	if err != nil {
		return out, err
	}
	if start < 1 || end < start || end > info.Pages || end-start+1 > MaxExtractPages {
		return out, fmt.Errorf("请选择有效 PDF 页码，每次最多提取 %d 页", MaxExtractPages)
	}
	text, parseErr := run(ctx, 25*time.Second, "pdftotext", 256<<10, "-f", strconv.Itoa(start), "-l", strconv.Itoa(end), "-layout", "-enc", "UTF-8", path, "-")
	text = cleanText(text)
	if parseErr == nil && meaningfulText(text) {
		return Extraction{Text: text, Method: "pdf_text", Warning: "文字由所选 PDF 页提取，请对照原页核对课文、生字和多音字。"}, nil
	}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if !Capabilities()["ocr"] {
		out.Text = text
		out.Warning = "扫描页暂未识别：需要简体中文 OCR 工具。可先手动填写课文和字词。"
		return out, nil
	}
	temp, err := os.MkdirTemp("", "lx04-textbook-ocr-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(temp)
	var pages []string
	// Render one bounded image at a time rather than rasterizing an entire book.
	for page := start; page <= end; page++ {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		prefix := filepath.Join(temp, "page-"+strconv.Itoa(page))
		_, err = run(ctx, 20*time.Second, "pdftoppm", 4096, "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-scale-to", "1600", "-singlefile", "-png", path, prefix)
		if err != nil {
			out.Warning = "扫描页识别未完成，请手动填写或缩小页码范围。"
			return out, nil
		}
		pageText, e := run(ctx, 25*time.Second, "tesseract", 128<<10, prefix+".png", "stdout", "-l", "chi_sim", "--psm", "3")
		if e != nil {
			out.Warning = "简体中文识别未完成，请对照原页手动填写。"
			return out, nil
		}
		pages = append(pages, cleanText(pageText))
		_ = os.Remove(prefix + ".png")
	}
	out.Text = cleanText(strings.Join(pages, "\n\n"))
	if meaningfulText(out.Text) {
		out.Method = "ocr"
		out.Warning = "扫描页由本机 OCR 识别，可能含错字、漏字和注音错误。请对照原页修订后再发布。"
	}
	return out, nil
}
