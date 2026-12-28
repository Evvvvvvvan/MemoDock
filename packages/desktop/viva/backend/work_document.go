package backend

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const knowledgeLimit = 50 << 20

var errDocument = errors.New("请选择50 MiB内、正文非空的PDF、TXT、Markdown、CSV、JSON、XML或HTML文件")

// 文档、交付物可能通过团队共享或项目Agent取回，原件和解析后的正文均不得包含本机配对凭据。
func (s *Store) checkWorkFile(name string, parts ...[]byte) error {
	secrets, err := s.deviceSecrets()
	if err != nil {
		return err
	}
	for _, part := range append(parts, []byte(name)) {
		if err := secrets.check(part); err != nil {
			return err
		}
		if (bytes.Contains(part, []byte("mdw")) || bytes.Contains(part, []byte("mdp1."))) && memoryRE(memoCredentialPattern).Match(part) {
			return errArchiveSecret
		}
	}
	return nil
}

func workFilename(name string) bool {
	return name != "" && name != "." && name != ".." && !zipForbidden.MatchString(name) && memoryLen(name) <= 240 && strings.TrimSpace(name) == name
}

func documentText(ctx context.Context, name string, raw []byte) (string, error) {
	if !workFilename(name) || len(raw) == 0 || len(raw) > knowledgeLimit {
		return "", errDocument
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	if strings.EqualFold(filepath.Ext(name), ".pdf") {
		return pdfText(ctx, raw)
	}
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return "", errDocument
	}
	var b strings.Builder
	add := func(text string) {
		if text = strings.TrimSpace(text); text != "" {
			b.WriteString(text)
			b.WriteByte('\n')
		}
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".markdown":
		return strings.TrimSpace(string(raw)), nil
	case ".json":
		if !json.Valid(raw) {
			return "", errDocument
		}
		return string(raw), nil
	case ".csv":
		r := csv.NewReader(bytes.NewReader(raw))
		r.ReuseRecord = true
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			fields, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", errDocument
			}
			add(strings.Join(fields, "\t"))
		}
	case ".xml":
		r := xml.NewDecoder(bytes.NewReader(raw))
		depth, roots := 0, 0
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			v, err := r.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", errDocument
			}
			switch value := v.(type) {
			case xml.StartElement:
				if depth == 0 {
					roots++
				}
				depth++
				if depth > 256 {
					return "", errDocument
				}
				for _, a := range value.Attr {
					add(a.Value)
				}
			case xml.EndElement:
				depth--
			case xml.CharData:
				if depth == 0 && len(bytes.TrimSpace(value)) > 0 {
					return "", errDocument
				}
				add(string(value))
			}
		}
		if roots != 1 || depth != 0 {
			return "", errDocument
		}
	case ".htm", ".html":
		z := html.NewTokenizer(bytes.NewReader(raw))
		skip := ""
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			switch z.Next() {
			case html.ErrorToken:
				if z.Err() != io.EOF {
					return "", errDocument
				}
				return strings.TrimSpace(b.String()), nil
			case html.StartTagToken:
				key, _ := z.TagName()
				switch string(key) {
				case "style", "script", "template", "noscript", "iframe":
					if skip == "" {
						skip = string(key)
					}
				}
			case html.EndTagToken:
				key, _ := z.TagName()
				if string(key) == skip {
					skip = ""
				}
			case html.TextToken:
				if skip == "" {
					add(string(z.Text()))
				}
			}
		}
	default:
		return "", errDocument
	}
	return strings.TrimSpace(b.String()), nil
}

// 按标题、段落和自然换行切分，长段保留邻接上下文，避免中文短语被截断后漏搜。
func documentChunks(text string, emit func(heading, body string) error) error {
	heading := ""
	for text != "" {
		part := storeClip(text, 1000)
		if end := strings.Index(part, "\n#"); end > 0 {
			part = part[:end+1]
		} else if len(part) < len(text) {
			if cut := strings.LastIndexByte(part, '\n'); cut > len(part)/2 {
				part = part[:cut+1]
			}
		}
		if strings.HasPrefix(part, "#") {
			line, _, _ := strings.Cut(part, "\n")
			heading = storeClip(strings.TrimSpace(strings.TrimLeft(line, "#")), 160)
		}
		if body := strings.TrimSpace(part); body != "" {
			if err := emit(heading, body); err != nil {
				return err
			}
		}
		step := len(part)
		if step < len(text) && !strings.HasSuffix(part, "\n") {
			tail := []rune(part)
			if len(tail) > 100 {
				step -= len(string(tail[len(tail)-100:]))
			}
		}
		text = text[step:]
	}
	return nil
}
