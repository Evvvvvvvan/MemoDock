package main

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/vivaui/viva/ui"
)

const listWindowSize = 96

// 首个可见项与选中的会话相互独立。记录消失时沿用其原下标，避免退回顶部。
type listPosition struct {
	ID    string  `json:"id,omitempty"`
	Index int     `json:"index,omitempty"`
	Inset float32 `json:"inset,omitempty"`
}

type listViewport struct {
	ids      []string
	start    int
	position listPosition
	restore  bool
	scope    string
	query    string
	saved    map[string]listPosition
	request  int
	fetching bool
	failed   bool
}

func (v *listViewport) changeScope(scope, query string) bool {
	if scope == v.scope && query == v.query {
		return false
	}
	if v.query == "" && v.scope != "" && v.position.ID != "" {
		if v.saved == nil {
			v.saved = map[string]listPosition{}
		}
		v.saved[v.scope] = v.position
	}
	v.position = v.positionFor(scope, query)
	v.scope, v.query = scope, query
	v.ids, v.start, v.restore = nil, 0, true
	v.request++
	v.fetching, v.failed = false, false
	return true
}

func (v *listViewport) positionFor(scope, query string) listPosition {
	if v.scope == scope && v.query == query {
		return v.position
	}
	if query == "" {
		return v.saved[scope]
	}
	return listPosition{}
}

func (v *listViewport) params(params map[string]any, scope, query string) {
	p := v.positionFor(scope, query)
	params["window"] = listWindowSize
	params["index"] = p.Index
	if p.Index != 0 || p.Inset > 0 {
		params["anchor"] = p.ID
	}
}

func (v *listViewport) replace(ids []string, start int) {
	v.ids, v.start = ids, start
	v.request++
	v.restore, v.fetching, v.failed = true, false, false
	p := &v.position
	if len(ids) == 0 {
		*p = listPosition{}
		return
	}
	if p.ID != "" && (p.Index != 0 || p.Inset > 0) {
		if i := slices.Index(ids, p.ID); i >= 0 {
			p.Index = i
		}
	}
	p.Index = min(max(0, p.Index), len(ids)-1)
	p.ID = ids[p.Index]
}

func (v *listViewport) observe(offset, step float32) {
	index := min(int(max(0, offset)/step), len(v.ids)-1)
	if index >= 0 {
		v.position = listPosition{ID: v.ids[index], Index: index, Inset: max(0, offset-float32(index)*step)}
	}
}

// 固定行高使滚动条直接覆盖全部结果。上下留白代替屏幕外的控件，拖到任意位置都无需逐段测量。
func (v *listViewport) draw(area ui.Box, step float32, reveal int, render func(int)) (int, int) {
	scroll := area.ScrollState()
	height := scroll.Viewport
	if height <= 0 {
		height = ui.PageBounds().Height
	}
	n := len(v.ids)
	if v.restore || scroll.Viewport <= 0 {
		v.restore = false
		scroll.ScrollTo(float32(v.position.Index)*step + min(max(0, v.position.Inset), step-1))
	}
	if reveal >= 0 {
		top := float32(reveal) * step
		if top < scroll.Offset || top+step > scroll.Offset+height {
			scroll.ScrollTo(max(0, top-(height-step)/2))
		}
	}
	if scroll.Viewport > 0 {
		scroll.Offset = min(scroll.Offset, max(0, float32(n)*step-height))
	}
	v.observe(scroll.Offset, step)
	first := min(n, int(scroll.Offset/step))
	last := min(n, int(math.Ceil(float64((scroll.Offset+height)/step))))
	lo, hi := max(0, first-2), min(n, last+2)
	area.DrawOver(func(_ *ui.DrawContext) {
		v.observe(scroll.Offset, step)
	}).Children(func() {
		if lo > 0 {
			ui.Column().Height(float32(lo) * step)
		}
		for i := lo; i < hi; i++ {
			ui.Key(v.ids[i])
			render(i)
		}
		if hi < n {
			ui.Column().Height(float32(n-hi) * step)
		}
	})
	return first, last
}

// 当前窗口接近边缘时提前补齐另一侧，滚动期间保留旧窗口，避免重复请求和清空画面。
func loadListWindow[T any](m *model, v *listViewport, first, last int, rows *[]T, method, query string) {
	if v.fetching || v.failed || last <= first {
		return
	}
	n, end := len(v.ids), v.start+len(*rows)
	const margin = 16
	if (v.start == 0 || first >= v.start+margin) && (end == n || last <= end-margin) {
		return
	}
	start := max(0, min((first+last-listWindowSize)/2, n-listWindowSize))
	stop := min(n, start+listWindowSize)
	if start == v.start && stop == end {
		return
	}
	// 连续滑动时复用两个窗口相交的行，尤其避免反复检索同一段正文的命中摘要。
	lo, hi := start, stop
	if start >= v.start && start < end && stop > end {
		lo = end
	} else if start < v.start && stop > v.start && stop <= end {
		hi = v.start
	}
	ids := v.ids[lo:hi]
	v.fetching = true
	v.request++
	request := v.request
	params := map[string]any{"q": query, "ids": ids, "window": listWindowSize}
	m.backend(method, []any{params}, nil, func(raw json.RawMessage, err error) {
		if request != v.request {
			return
		}
		v.fetching = false
		var data struct{ Items []T }
		if err == nil {
			err = json.Unmarshal(raw, &data)
		}
		if err != nil {
			v.failed = true
			m.fail(err)
			return
		}
		if len(data.Items) != len(ids) {
			// 读取窗口前发生删除时重新取结果顺序，禁止将后一行关联到已删除的记录。
			v.failed = true
			m.refreshSoon()
			return
		}
		// 拖动滚动条后迅速折返时，迟到的窗口不能挤走仍在屏幕上的内容。
		at := v.position.Index
		if (at < start || at >= stop) && at >= v.start && at < end {
			return
		}
		if lo > start || hi < stop {
			next := make([]T, stop-start)
			if lo > start {
				copy(next, (*rows)[start-v.start:])
			} else {
				copy(next[hi-start:], *rows)
			}
			copy(next[lo-start:], data.Items)
			data.Items = next
		}
		v.start, *rows = start, data.Items
	})
}
