package service

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Pure-Go (CGO_ENABLED=0) lazy, resumable single-pass top-level JSON body index.
//
// Large gateway payloads (e.g. 200KB–2MB Codex / Claude tool-heavy requests) are
// queried for many top-level fields (model, stream, service_tier, reasoning.effort,
// store, input, tools, ...). Repeated gjson.GetBytes calls rescan from byte 0
// and squash huge nested arrays/objects on every lookup. BodyTop scans top-level
// members at most once per distinct body slice on a gin.Context and falls back to
// gjson for any non-plain path or non-strictly-well-formed construct.

const (
	bodyTopMaxMembers       = 1024
	bodyTopMaxNestedBytes   = 4 << 10
	bodyTopMaxNestedEntries = 8
	bodyTopDefaultMinBytes  = 16 << 10

	bodyTopMemoKey = "__sub2api_body_top_memo"
)

var bodyTopMinBytes atomic.Int64

func init() { bodyTopMinBytes.Store(bodyTopDefaultMinBytes) }

type topMember struct{ keyStart, keyEnd, valStart, valEnd int32 }

type topScan struct {
	i       int
	started bool
	first   bool
	done    bool
	failed  bool
}

type bodyTopIndex struct {
	body []byte

	mu      sync.Mutex
	scan    topScan
	members []topMember

	validOnce sync.Once
	valid     bool
}

type bodyTopMemo struct {
	slots [2]atomic.Pointer[bodyTopIndex]
	next  atomic.Uint32
}

// BodyTop answers top-level JSON queries against a request body.
type BodyTop struct {
	body []byte
	idx  *bodyTopIndex
}

// RequestBodyTop returns a memoized top-level index handle for body on c.
// Small bodies, nil gin.Context, or WebSocket contexts bypass the memo and
// forward directly to gjson.
func RequestBodyTop(c *gin.Context, body []byte) BodyTop {
	if c == nil || int64(len(body)) < bodyTopMinBytes.Load() {
		return BodyTop{body: body}
	}
	var memo *bodyTopMemo
	if v, ok := c.Get(bodyTopMemoKey); ok {
		memo, _ = v.(*bodyTopMemo)
	}
	if memo == nil {
		if c.Request == nil || c.IsWebsocket() {
			return BodyTop{body: body}
		}
		memo = &bodyTopMemo{}
		c.Set(bodyTopMemoKey, memo)
	}
	for i := range memo.slots {
		if x := memo.slots[i].Load(); x != nil && x.holds(body) {
			return BodyTop{body: body, idx: x}
		}
	}
	x := &bodyTopIndex{body: body}
	for i := range memo.slots {
		if memo.slots[i].CompareAndSwap(nil, x) {
			return BodyTop{body: body, idx: x}
		}
	}
	memo.slots[memo.next.Add(1)&1].Store(x)
	return BodyTop{body: body, idx: x}
}

// EvictStaleBodyTopSlots clears cached BodyTop slots on c that do not match
// currentBody so superseded pre-rewrite bodies become eligible for GC before
// waiting on upstream TTFB.
func EvictStaleBodyTopSlots(c *gin.Context, currentBody []byte) {
	if c == nil {
		return
	}
	v, ok := c.Get(bodyTopMemoKey)
	if !ok {
		return
	}
	memo, _ := v.(*bodyTopMemo)
	if memo == nil {
		return
	}
	for i := range memo.slots {
		if x := memo.slots[i].Load(); x != nil && !x.holds(currentBody) {
			memo.slots[i].CompareAndSwap(x, nil)
		}
	}
}

// Get behaves like gjson.GetBytes(body, path).
func (t BodyTop) Get(path string) gjson.Result {
	if t.idx != nil {
		if r, ok := t.idx.get(path); ok {
			return r
		}
	}
	return gjson.GetBytes(t.body, path)
}

// Valid behaves like gjson.ValidBytes(body), cached once per indexed body.
func (t BodyTop) Valid() bool {
	if t.idx != nil {
		return t.idx.isValid()
	}
	return validJSON(t.body) || gjson.ValidBytes(t.body)
}

func (x *bodyTopIndex) holds(body []byte) bool {
	return len(x.body) == len(body) && unsafe.SliceData(x.body) == unsafe.SliceData(body)
}

func (x *bodyTopIndex) isValid() bool {
	x.validOnce.Do(func() { x.valid = validJSON(x.body) || gjson.ValidBytes(x.body) })
	return x.valid
}

func (x *bodyTopIndex) get(path string) (res gjson.Result, handled bool) {
	first, rest, nested := strings.Cut(path, ".")
	if !plainTopKey(first) || (nested && !plainTopKey(rest)) {
		return gjson.Result{}, false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	entered := 0
	for k := 0; ; k++ {
		if k == len(x.members) && !x.advance() {
			return gjson.Result{}, !x.scan.failed
		}
		m := &x.members[k]
		if string(x.body[m.keyStart:m.keyEnd]) != first {
			continue
		}
		if !nested {
			return x.valueResult(m), true
		}
		switch x.body[m.valStart] {
		case '{':
		case '[':
			return gjson.Result{}, false
		default:
			continue
		}
		if entered++; entered > bodyTopMaxNestedEntries {
			return gjson.Result{}, false
		}
		sub := x.body[m.valStart:m.valEnd]
		if len(sub) > bodyTopMaxNestedBytes || !validJSON(sub) {
			return gjson.Result{}, false
		}
		if r := gjson.Get(jsonView(sub), rest); r.Exists() {
			r = detachResult(r)
			r.Index += int(m.valStart)
			return r, true
		}
	}
}

func (x *bodyTopIndex) advance() bool {
	sc := &x.scan
	if sc.done || sc.failed {
		return false
	}
	b := x.body
	s := jsonView(b)
	n := len(s)
	i := sc.i
	if !sc.started {
		sc.started = true
		if n > 1<<31-2 {
			return sc.fail()
		}
		if i = skipJSONWhitespace(b, 0); i >= n || s[i] != '{' {
			return sc.fail()
		}
		i++
		sc.first = true
		x.members = make([]topMember, 0, 16)
	}
	if i = skipJSONWhitespace(b, i); i >= n {
		return sc.fail()
	}
	switch {
	case s[i] == '}':
		sc.done = skipJSONWhitespace(b, i+1) == n
		sc.failed = !sc.done
		return false
	case sc.first:
	case s[i] == ',':
		if i = skipJSONWhitespace(b, i+1); i >= n {
			return sc.fail()
		}
	default:
		return sc.fail()
	}
	sc.first = false
	if s[i] != '"' || len(x.members) >= bodyTopMaxMembers {
		return sc.fail()
	}
	keyEnd, escaped, ok := jsonSkipString(s, i)
	if !ok || escaped {
		return sc.fail()
	}
	m := topMember{keyStart: int32(i + 1), keyEnd: int32(keyEnd - 1)}
	if i = skipJSONWhitespace(b, keyEnd); i >= n || s[i] != ':' {
		return sc.fail()
	}
	if i = skipJSONWhitespace(b, i+1); i >= n {
		return sc.fail()
	}
	valEnd, ok := topSkipValue(b, i)
	if !ok {
		return sc.fail()
	}
	m.valStart, m.valEnd = int32(i), int32(valEnd)
	x.members = append(x.members, m)
	sc.i = valEnd
	return true
}

func (sc *topScan) fail() bool {
	sc.failed = true
	return false
}

func (x *bodyTopIndex) valueResult(m *topMember) gjson.Result {
	raw := jsonView(x.body[m.valStart:m.valEnd])
	idx := int(m.valStart)
	switch raw[0] {
	case '{', '[':
		return gjson.Result{Type: gjson.JSON, Raw: raw, Index: idx}
	case 't':
		return gjson.Result{Type: gjson.True, Raw: "true", Index: idx}
	case 'f':
		return gjson.Result{Type: gjson.False, Raw: "false", Index: idx}
	case 'n':
		return gjson.Result{Type: gjson.Null, Raw: "null", Index: idx}
	case '"':
		r := gjson.Parse(raw)
		r.Raw, r.Index = raw, idx
		return detachResult(r)
	}
	num, _ := strconv.ParseFloat(raw, 64)
	return gjson.Result{Type: gjson.Number, Raw: strings.Clone(raw), Num: num, Index: idx}
}

func detachResult(r gjson.Result) gjson.Result {
	switch r.Type {
	case gjson.True:
		r.Raw = "true"
	case gjson.False:
		r.Raw = "false"
	case gjson.Null:
		r.Raw = "null"
	case gjson.Number:
		r.Raw = strings.Clone(r.Raw)
	case gjson.String:
		raw := strings.Clone(r.Raw)
		if strings.IndexByte(raw, '\\') < 0 {
			r.Str = raw[1 : len(raw)-1]
		}
		r.Raw = raw
	}
	return r
}

func plainTopKey(s string) bool {
	digits := s != ""
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == '-':
			digits = false
		default:
			return false
		}
	}
	return s != "" && !digits
}

var topSquashClass = [256]uint8{'"': 2, '{': 3, '[': 3, '(': 3, '}': 1, ']': 1, ')': 1}

func topSkipValue(b []byte, i int) (end int, ok bool) {
	s := jsonView(b)
	n := len(s)
	switch c := s[i]; {
	case c == '"':
		end, _, ok = jsonSkipString(s, i)
		return end, ok
	case c == '{' || c == '[':
		for depth := 0; i < n; {
			switch topSquashClass[s[i]] {
			case 3:
				depth++
				i++
			case 1:
				depth--
				i++
				if depth == 0 {
					return i, true
				}
			case 2:
				if i, _, ok = jsonSkipString(s, i); !ok {
					return n, false
				}
			default:
				i++
			}
		}
		return n, false
	case c == 't':
		ok, end = validJSONLiteral(b, i, "true"), i+4
	case c == 'f':
		ok, end = validJSONLiteral(b, i, "false"), i+5
	case c == 'n':
		ok, end = validJSONLiteral(b, i, "null"), i+4
	case c == '-' || (c >= '0' && c <= '9'):
		end, ok = validJSONNumber(b, i)
	}
	if !ok || end >= n {
		return end, false
	}
	switch s[end] {
	case ' ', '\t', '\n', '\r', ',', '}':
		return end, true
	}
	return end, false
}
