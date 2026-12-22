package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"
)

type readerDocument struct {
	raw, query        string
	selectedCode      int
	view              md.State
	dragging, hasCode bool
	handlers          ui.Handlers
	parsed            markdown.Document
	source            string
	width, size       float32
	indent            float32
}

// 中文标点不能放在行首。把标点前的汉字或英文单词单列为一个排版片段，
// 使 Viva 回退换行时能整词移动，不必在原文中插入空格或隐藏字符。
var readerWordEnd = regexp.MustCompile(`(?:[A-Za-z0-9_]+|\p{Han})[，。、；：！？）」』》】]`)

func readerParse(doc *markdown.Document, source string) {
	doc.Parse(source)
	for i, block := range doc.Blocks {
		if block.Kind != markdown.Paragraph && block.Kind != markdown.Heading && block.Kind != markdown.Item {
			continue
		}
		spans := doc.Spans(&block)
		var parts []markdown.Span
		for j, span := range spans {
			if span.Style&markdown.Mono == 0 && span.Image == "" {
				start := 0
				for _, pos := range readerWordEnd.FindAllStringIndex(span.Text, -1) {
					if pos[0] == 0 {
						continue
					}
					if parts == nil {
						parts = append(parts, spans[:j]...)
					}
					part := span
					part.Text = span.Text[start:pos[0]]
					parts = append(parts, part)
					start = pos[0]
				}
				span.Text = span.Text[start:]
			}
			if parts != nil {
				parts = append(parts, span)
			}
		}
		if parts == nil {
			continue
		}
		// 仅替换有断词风险的文本块，代码、表格、链接和原有样式由原生解析器保留。
		n := len(doc.Blocks)
		switch block.Kind {
		case markdown.Paragraph:
			doc.AppendParagraph(block.Quote, block.Level, parts)
		case markdown.Heading:
			doc.AppendHeading(block.Quote, block.Level, parts)
		case markdown.Item:
			doc.AppendItem(block.Quote, block.Level, block.Number, parts)
		}
		doc.Blocks[i] = doc.Blocks[n]
		doc.Blocks[i].Start, doc.Blocks[i].End = block.Start, block.End
		doc.Blocks = doc.Blocks[:n]
	}
}

// 虚拟列表在安排行位置前需要真实行高，先按可用宽度排版，避免向上滚动时新出现的长消息推走正文。
func (d *readerDocument) MeasureWidth(*ui.LayoutContext) float32 { return 0 }

func (d *readerDocument) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	ctx.SetWidth(0, bounds.Width)
}

func (d *readerDocument) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
	ctx.SetHeight(0, bounds.Height)
}

func (d *readerDocument) MeasureHeight(ctx *ui.LayoutContext) float32 {
	v := &d.view
	width := ctx.ContentWidth()
	canvas := ctx.Frame.Canvas()
	if d.source != v.Source {
		readerParse(&d.parsed, v.Source)
		d.source, d.width = v.Source, 0
	}
	if d.width != width || d.size != v.Style.Size {
		d.width, d.size = width, v.Style.Size
		// Viva的顶层列表序号有18点可用，双位数或大字号需要额外的左边距。
		d.indent = 0
		for _, block := range d.parsed.Blocks {
			if block.Kind == markdown.Item && block.Number > 0 && block.Level == 0 && block.Quote == 0 {
				label := strconv.Itoa(block.Number) + "."
				d.indent = max(d.indent, canvas.TextWidth(label, d.size)-18)
			}
		}
		// 为行末标点留出一个字的悬挂空间，避免混排时整行字形越过裁切边界。
		v.View.Layout(canvas, v.Style, &d.parsed, max(1, d.width-d.size-d.indent))
	}
	return max(v.Height(), v.Style.LineHeight)
}

func (d *readerDocument) draw(c *ui.DrawContext) {
	v := &d.view
	v.View.Paint(c.Canvas, components.MarkdownPaint{
		Look: v.Look, X: c.Rect.X + d.indent, Y: c.Rect.Y, Clip: c.Rect,
		Selection: v.Selection, Links: d.handlers.Parts(),
	})
}

// 代码着色按行处理，偏移沿用 Markdown 绘制器的 UTF-8 字节单位。
var readerCodeToken = regexp.MustCompile(`//.*|/\*.*?\*/|#.*|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\b(?:0[xX][0-9a-fA-F]+|\d+(?:\.\d+)?)\b|[a-zA-Z_$][a-zA-Z_$\d]*`)

func readerHighlight(language, line string, dst []md.CodeRun) []md.CodeRun {
	if language == "diff" && len(line) > 0 && (line[0] == '+' || line[0] == '-') {
		class := md.CodeAdded
		if line[0] == '-' {
			class = md.CodeRemoved
		}
		return append(dst, md.CodeRun{Start: 0, End: len(line), Class: class})
	}
	for _, pos := range readerCodeToken.FindAllStringIndex(line, -1) {
		token := line[pos[0]:pos[1]]
		var class md.CodeClass
		switch {
		case token[0] == '/' || token[0] == '#':
			class = md.CodeComment
		case token[0] == '"' || token[0] == '\'':
			class = md.CodeString
			if strings.HasPrefix(strings.TrimSpace(line[pos[1]:]), ":") {
				class = md.CodeKey
			}
		case token[0] >= '0' && token[0] <= '9':
			class = md.CodeNumber
		case token[0] == '$':
			class = md.CodeVariable
		default:
			switch token {
			case "import", "export", "default", "from", "const", "let", "var", "func", "function", "class", "extends", "interface", "type", "struct", "public", "private", "static", "void", "package", "enum", "new", "async", "await", "yield", "try", "catch", "except", "throw", "finally", "if", "then", "else", "elif", "for", "in", "range", "while", "switch", "case", "break", "continue", "return", "def", "true", "false", "null", "nil", "True", "False", "None", "defer", "go", "map", "select", "chan", "int", "string", "bool", "fn", "use", "mut", "SELECT", "FROM", "WHERE", "INSERT", "INTO", "VALUES", "UPDATE", "SET", "DELETE", "JOIN", "ON", "AS", "GROUP", "BY", "ORDER", "AND", "OR", "LIMIT":
				class = md.CodeKeyword
			default:
				if !strings.HasPrefix(strings.TrimSpace(line[pos[1]:]), "(") {
					continue
				}
				class = md.CodeFunction
			}
		}
		dst = append(dst, md.CodeRun{Start: pos[0], End: pos[1], Class: class})
	}
	return dst
}

func safeReaderLink(value string) bool {
	link, err := url.Parse(value)
	return err == nil && (link.Scheme == "http" || link.Scheme == "https") && link.Hostname() != "" && link.User == nil
}

func (d *readerDocument) pointer(event gfx.PointerEvent) gfx.EventResult {
	view := &d.view
	if link, ok := event.Target.In(d.handlers.Parts()); ok && link < view.LinkCount() {
		if event.Kind == gfx.PointerUp && event.Button == gfx.PointerButtonPrimary {
			if target := view.Link(link); safeReaderLink(target) {
				openPath(target, true)
			}
		}
		return gfx.EventResult{Handled: true}
	}
	if event.Kind == gfx.PointerExit || event.Kind == gfx.PointerMove && !event.Captured {
		d.dragging = false
		return gfx.EventResult{}
	}
	offset, ok := view.OffsetAt(gfx.Point{X: event.X, Y: event.Y})
	if !ok {
		return gfx.EventResult{}
	}
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
		d.dragging = true
		view.Selection = md.Selection{Anchor: offset, Focus: offset}
	} else if d.dragging {
		view.Selection.Focus = offset
		if event.Kind == gfx.PointerUp {
			d.dragging = false
		}
	} else {
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Focus: event.Target, Repaint: true}
}

func (d *readerDocument) key(event gfx.KeyEvent) gfx.EventResult {
	if !event.Release && event.Modifiers&(gfx.ModifierMeta|gfx.ModifierControl) != 0 {
		switch strings.ToLower(event.Text) {
		case "c":
			if text := d.view.SelectedText(); text != "" {
				return gfx.EventResult{Handled: true, ClipboardText: text}
			}
		case "a":
			d.view.Selection = md.Selection{Focus: d.view.TextLen()}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

func (m *model) readerMarkdown(key, raw string, thought bool) {
	doc := m.reading.documents[key]
	if doc == nil || doc.raw != raw {
		doc = &readerDocument{raw: raw}
		m.reading.documents[key] = doc
		doc.view.Source = raw
		doc.handlers.Cursor = gfx.PointerCursorText
		doc.handlers.Pointer = doc.pointer
		doc.handlers.Key = doc.key
		m.resolveReaderMath(key, doc)
	}
	state := &doc.view
	t := ui.PageTheme()
	font := float32(15 + m.zoom)
	state.Look = components.MarkdownLookFor(*t)
	state.Look.Code[md.CodeComment] = t.MutedForeground
	state.Look.Code[md.CodeString] = t.Chart[1]
	state.Look.Code[md.CodeNumber] = t.Chart[2]
	state.Look.Code[md.CodeFunction] = t.Chart[3]
	state.Look.Code[md.CodeVariable] = t.Chart[4]
	state.Look.Code[md.CodeKeyword] = t.Info
	state.Look.Code[md.CodeKey] = t.Info
	state.Look.Code[md.CodeAdded] = t.Success
	state.Look.Code[md.CodeRemoved] = t.Danger
	label := tr("消息正文")
	if thought {
		label = tr("思考过程")
		font -= 2
		state.Look.Text = t.MutedForeground
	}
	state.Style = md.Style{Size: font, LineHeight: font * 1.58, FillTables: true, Highlight: readerHighlight}
	ui.Key(key)
	ui.CustomLayout(doc).FillWidth().Children(func() {
		ui.Control(label, &doc.handlers).Draw(doc.draw).DrawOver(func(_ *ui.DrawContext) {
			// 首次布局或缩放后按实际行高撑开消息，避免超长正文遮住下一条。
			redraw := len(state.Codes()) > 0 && !doc.hasCode
			doc.hasCode = len(state.Codes()) > 0
			if query := m.reading.text; doc.query != query {
				doc.query = query
				state.Selection = md.Selection{}
				if query != "" {
					plain := state.PlainText()
					for _, word := range strings.Fields(query) {
						re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(word))
						if err != nil {
							continue
						}
						if pos := re.FindStringIndex(plain); pos != nil {
							state.Selection = md.Selection{Anchor: pos[0], Focus: pos[1]}
							r := &m.reading
							if r.jumpMatch && r.target >= 0 && r.target < len(m.reader.Messages) && r.jumpY == 0 {
								id := m.reader.Messages[r.target].ID
								if key == id || key == id+":thought" {
									if caret, ok := state.CaretAt(pos[0]); ok {
										r.jumpY = caret.Y
										r.jumpMatch = false
									}
								}
							}
							break
						}
					}
				}
				redraw = true
			}
			if redraw {
				m.wake.Invalidate()
			}
		})
	})
	// 预览可能截断围栏代码块，只有原文才能提供完整的代码复制操作。
	if _, clipped := m.reading.page.clipped[key]; clipped && !m.reading.expanded[key] {
		return
	}
	if codes := state.Codes(); len(codes) > 0 {
		doc.selectedCode = min(doc.selectedCode, len(codes)-1)
		ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
			if len(codes) > 1 {
				indices := make([]int, len(codes))
				for i := range indices {
					indices[i] = i
				}
				ui.Select(&doc.selectedCode, indices, func(i int) string { return fmt.Sprintf(tr("代码块 %d"), i+1) }).Width(130)
			}
			if ui.Button(tr("复制代码")).XSmall().Outline().Tooltip(short(codes[doc.selectedCode].Text, 140)).Clicked() {
				m.copyReaderText(codes[doc.selectedCode].Text)
			}
		})
	}
}
