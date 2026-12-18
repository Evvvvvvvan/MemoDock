package main

import (
	"encoding/json"
	"encoding/xml"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// 先跳过围栏和行内代码，避免代码里的美元变量被识别成数学公式。
var readerFormula = regexp.MustCompile("(?s)\x60\x60\x60.*?(?:\x60\x60\x60|$)|~~~.*?(?:~~~|$)|\x60[^\x60\\n]*\x60|" +
	`\\\$|\$\$.+?\$\$|\\\[.+?\\\]|\\\(.+?\\\)|\$`)

type readerEquation struct {
	start, end int
	source     string
}

func readerEquations(raw string) []readerEquation {
	if !strings.ContainsAny(raw, "$\\") {
		return nil
	}
	var matches []readerEquation
	open := -1
	for _, pos := range readerFormula.FindAllStringIndex(raw, 512) {
		token := raw[pos[0]:pos[1]]
		start, width := pos[0], 2
		if token == "$" {
			// 单美元符号也用于金额和命令行变量。无效配对的右标记仍有可能是下一条公式的开头。
			start, open, width = open, start, 1
			if start < 0 || pos[0]-start > 2049 {
				continue
			}
			if pos[1] < len(raw) {
				next := raw[pos[1]]
				if next >= '0' && next <= '9' || next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z' || next == '_' {
					continue
				}
			}
			inner := raw[start+1 : pos[0]]
			if strings.TrimSpace(inner) != inner || strings.ContainsAny(inner, "\r\n\"") || strings.Contains(inner, "**") || strings.HasSuffix(inner, "/") {
				continue
			}
		} else if token[0] != '\\' && token[0] != '$' || len(token) <= 4 {
			open = -1
			continue
		}
		open = -1
		if pos[1]-start <= 2*width || pos[1]-start > 2048+2*width {
			continue
		}
		source := raw[start+width : pos[1]-width]
		if strings.TrimSpace(source) == "" {
			continue
		}
		matches = append(matches, readerEquation{start, pos[1], source})
		if len(matches) == 32 {
			break
		}
	}
	return matches
}

type mathNode struct {
	XMLName  xml.Name
	Value    string     `xml:",chardata"`
	Children []mathNode `xml:",any"`
}

func mathScript(value string, super bool) string {
	alphabet := []rune("₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎")
	fallback := "_"
	if super {
		alphabet = []rune("⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾")
		fallback = "^"
	}
	var out strings.Builder
	for _, r := range value {
		if r == '−' {
			r = '-'
		}
		index := strings.IndexRune("0123456789+-=()", r)
		if index < 0 {
			return fallback + "(" + value + ")"
		}
		out.WriteRune(alphabet[index])
	}
	return out.String()
}

func mathGroup(value string) string {
	if utf8.RuneCountInString(value) > 1 {
		return "(" + value + ")"
	}
	return value
}

func (node mathNode) linear(depth int) string {
	if node.XMLName.Local == "annotation" || depth > 64 {
		return ""
	}
	if len(node.Children) == 0 {
		return node.Value
	}
	parts := make([]string, len(node.Children))
	for i, child := range node.Children {
		parts[i] = child.linear(depth + 1)
	}
	switch node.XMLName.Local {
	case "msqrt":
		return "√" + mathGroup(strings.Join(parts, ""))
	case "mtable":
		return strings.Join(parts, " ; ")
	case "mtr":
		return strings.Join(parts, "  ")
	}
	if len(parts) == 2 {
		switch node.XMLName.Local {
		case "mfrac":
			return mathGroup(parts[0]) + "⁄" + mathGroup(parts[1])
		case "mroot":
			return mathScript(parts[1], true) + "√" + mathGroup(parts[0])
		case "msup", "mover":
			return parts[0] + mathScript(parts[1], true)
		case "msub", "munder":
			return parts[0] + mathScript(parts[1], false)
		}
	}
	if len(parts) == 3 && (node.XMLName.Local == "msubsup" || node.XMLName.Local == "munderover") {
		return parts[0] + mathScript(parts[1], false) + mathScript(parts[2], true)
	}
	return strings.Join(parts, "")
}

func renderReaderMath(raw string, expressions []readerEquation, results []string) string {
	var out strings.Builder
	last := 0
	for i, expr := range expressions {
		if i >= len(results) || results[i] == "" {
			continue
		}
		var root mathNode
		if xml.Unmarshal([]byte(results[i]), &root) != nil {
			continue
		}
		text := root.linear(0)
		if text == "" || strings.Contains(text, "\x60") {
			continue
		}
		out.WriteString(raw[last:expr.start])
		out.WriteString("\x60" + text + "\x60")
		last = expr.end
	}
	if last == 0 {
		return raw
	}
	out.WriteString(raw[last:])
	return out.String()
}

func (m *model) resolveReaderMath(key string, doc *readerDocument) {
	matches := readerEquations(doc.raw)
	if len(matches) == 0 {
		return
	}
	values := make([]string, len(matches))
	for i, item := range matches {
		values[i] = item.source
	}
	go func() {
		results := layoutExpressions(m.assets, values)
		if len(results) == 0 {
			return
		}
		m.post(func() {
			if m.reading.documents[key] != doc {
				return
			}
			doc.view.Source = renderReaderMath(doc.raw, matches, results)
			doc.query = ""
		})
	}()
}

var mathMu sync.Mutex

func layoutExpressions(assets string, values []string) []string {
	mathMu.Lock()
	defer mathMu.Unlock()
	data, err := json.Marshal(values)
	if err != nil {
		return nil
	}
	var results []string
	if json.Unmarshal(mathLayout(assets, data), &results) != nil {
		return nil
	}
	return results
}
