package service

import (
	"slices"

	"github.com/tidwall/gjson"
)

// jsonSpanPatcher batches small edits against an immutable JSON payload and
// emits the patched result in a single allocation and copy, avoiding O(N * len)
// repeated sjson.Set* passes.
type jsonSpanPatcher struct {
	doc      []byte
	patches  []jsonSpanPatch
	delta    int
	unsorted bool
	bad      bool
}

type jsonSpanPatch struct {
	start, end int
	comma      bool
	text       string
}

func newJSONSpanPatcher(doc []byte) *jsonSpanPatcher {
	return &jsonSpanPatcher{doc: doc}
}

func jsonResultSpan(doc []byte, v gjson.Result) (start, end int, ok bool) {
	start, end = v.Index, v.Index+len(v.Raw)
	if start <= 0 || end <= start || end > len(doc) || string(doc[start:end]) != v.Raw {
		return 0, 0, false
	}
	return start, end, true
}

func (p *jsonSpanPatcher) add(start, end int, comma bool, text string) {
	if n := len(p.patches); n > 0 && start < p.patches[n-1].end {
		p.unsorted = true
	}
	p.patches = append(p.patches, jsonSpanPatch{start: start, end: end, comma: comma, text: text})
	p.delta += len(text) - (end - start)
	if comma {
		p.delta++
	}
}

func (p *jsonSpanPatcher) replace(v gjson.Result, text string) {
	start, end, ok := jsonResultSpan(p.doc, v)
	if !ok {
		p.bad = true
		return
	}
	p.add(start, end, false, text)
}

func (p *jsonSpanPatcher) insertAt(at int, text string) {
	if at < 0 || at > len(p.doc) {
		p.bad = true
		return
	}
	p.add(at, at, false, text)
}

func (p *jsonSpanPatcher) insertAfterOpen(v gjson.Result, text string) {
	start, end, ok := jsonResultSpan(p.doc, v)
	if !ok || (p.doc[start] != '[' && p.doc[start] != '{') || end-start < 2 {
		p.bad = true
		return
	}
	p.add(start+1, start+1, false, text)
}

func (p *jsonSpanPatcher) appendMember(obj gjson.Result, member string) {
	start, end, ok := jsonResultSpan(p.doc, obj)
	if !ok {
		p.bad = true
		return
	}
	p.appendMemberIn(start, end, member)
}

func (p *jsonSpanPatcher) appendMemberIn(start, end int, member string) {
	if start < 0 || end-start < 2 || end > len(p.doc) || p.doc[start] != '{' || p.doc[end-1] != '}' {
		p.bad = true
		return
	}
	comma := false
	for _, c := range p.doc[start+1 : end] {
		if c <= ' ' {
			continue
		}
		comma = c != '}' && c != ']'
		break
	}
	p.add(end-1, end-1, comma, member)
}

func (p *jsonSpanPatcher) dirty() bool { return len(p.patches) > 0 }

func (p *jsonSpanPatcher) applyIfValid(region gjson.Result) ([]byte, bool) {
	if !p.dirty() || !gjson.Valid(region.Raw) {
		return p.doc, false
	}
	return p.apply()
}

func (p *jsonSpanPatcher) apply() (out []byte, changed bool) {
	if p.bad || len(p.patches) == 0 {
		return p.doc, false
	}
	if p.unsorted {
		slices.SortStableFunc(p.patches, func(a, b jsonSpanPatch) int {
			if a.start != b.start {
				return a.start - b.start
			}
			return a.end - b.end
		})
	}
	pos := 0
	for _, pt := range p.patches {
		if pt.start < pos || pt.end < pt.start || pt.end > len(p.doc) {
			return p.doc, false
		}
		pos = pt.end
	}
	out = make([]byte, 0, len(p.doc)+p.delta)
	pos = 0
	for _, pt := range p.patches {
		out = append(out, p.doc[pos:pt.start]...)
		if pt.comma {
			out = append(out, ',')
		}
		out = append(out, pt.text...)
		pos = pt.end
	}
	out = append(out, p.doc[pos:]...)
	return out, true
}
