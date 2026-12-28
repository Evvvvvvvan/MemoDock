package backend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

const PDFReaderFlag = "--memodock-document-pdf"

var pdfSlot = make(chan struct{}, 1)

// 对不可信的PDF使用独立进程，限制同时解析数、运行时间和返回正文，解析器异常不影响桌面资料库。
func pdfText(ctx context.Context, body []byte) (string, error) {
	if !bytes.HasPrefix(body, []byte("%PDF-")) {
		return "", errDocument
	}
	select {
	case pdfSlot <- struct{}{}:
		defer func() { <-pdfSlot }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	timed, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(timed, exe, PDFReaderFlag)
	cmd.Stdin = bytes.NewReader(body)
	out, e := cmd.StdoutPipe()
	if e != nil {
		return "", e
	}
	if e = cmd.Start(); e != nil {
		return "", e
	}
	text, readErr := io.ReadAll(io.LimitReader(out, knowledgeLimit+1))
	if len(text) > knowledgeLimit || readErr != nil {
		cancel()
	}
	if e = cmd.Wait(); e != nil || readErr != nil || len(text) > knowledgeLimit || len(bytes.TrimSpace(text)) == 0 {
		return "", errors.New("PDF无法提取正文，请检查文件、加密或扫描件")
	}
	return string(text), nil
}

// 只从管道收发资料，绝不根据文件名打开本机路径。
func PDFReader() int {
	debug.SetMemoryLimit(256 << 20)
	debug.SetMaxStack(8 << 20)
	go func() {
		for range time.Tick(100 * time.Millisecond) {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			if stats.HeapAlloc > 384<<20 {
				os.Exit(1)
			}
		}
	}()
	raw, e := io.ReadAll(io.LimitReader(os.Stdin, knowledgeLimit+1))
	if e != nil || len(raw) > knowledgeLimit {
		return 1
	}
	reader, e := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return 1
	}
	n := reader.NumPage()
	if n < 1 || n > 10000 {
		return 1
	}
	size := 0
	for i := 1; i <= n; i++ {
		page := reader.Page(i)
		text, err := page.GetPlainText(nil)
		if err != nil {
			return 1
		}
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		size += len(text) + 32
		if size > knowledgeLimit {
			return 1
		}
		if _, err = fmt.Fprintf(os.Stdout, "# Page %d\n%s\n", i, text); err != nil {
			return 1
		}
	}
	if size == 0 {
		return 1
	}
	return 0
}
