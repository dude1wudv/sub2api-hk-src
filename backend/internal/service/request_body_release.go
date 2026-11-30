package service

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

// ReleaseRequestBodyReferences clears request-body memos attached to gin.Context
// once the handler chain completes. Gin pools gin.Context instances across
// requests and async billing/logging tasks may retain references; clearing these
// slots lets multi-MB request buffers be collected immediately.
func ReleaseRequestBodyReferences(c *gin.Context) {
	if c == nil {
		return
	}
	if v, ok := c.Get(bodyTopMemoKey); ok {
		if memo, _ := v.(*bodyTopMemo); memo != nil {
			for i := range memo.slots {
				memo.slots[i].Store(nil)
			}
		}
	}
}

// ReleaseRequestBodyReferencesForMidStream clears body memos on gin.Context
// during committed SSE streaming while leaving scalar metadata intact.
func ReleaseRequestBodyReferencesForMidStream(c *gin.Context) {
	ReleaseRequestBodyReferences(c)
}

// releaseUpstreamRequestPayload clears Body and GetBody on both the caller's
// request and resp.Request immediately after Do/DoWithTLS returns, so net/http
// and transport shallow copies do not pin outbound request body slices during
// long-running streaming responses.
func releaseUpstreamRequestPayload(req *http.Request, resp *http.Response) {
	if req != nil {
		if r, ok := req.Body.(interface{ Release() }); ok {
			r.Release()
		}
		req.Body = nil
		req.GetBody = nil
	}
	if resp != nil && resp.Request != nil && resp.Request != req {
		if r, ok := resp.Request.Body.(interface{ Release() }); ok {
			r.Release()
		}
		resp.Request.Body = nil
		resp.Request.GetBody = nil
	}
}

type requestBodyReleaseHookContextKey struct{}

const requestBodyReleaseHookGinKey = "__sub2api_request_body_release_hook"

type serviceBodyReleaseEntry struct {
	id uint64
	fn func(account *Account)
}

// RequestBodyReleaseHook coordinates idempotent mid-stream release of handler
// and service request body buffers once SSE streaming commits past all retry
// and failover boundaries.
type RequestBodyReleaseHook struct {
	mu                 sync.Mutex
	once               sync.Once
	nextID             uint64
	handlerFn          func(account *Account)
	serviceFns         []serviceBodyReleaseEntry
	inputUsageObserved atomic.Bool
}

// WithRequestBodyReleaseHook attaches a RequestBodyReleaseHook to ctx and c.
func WithRequestBodyReleaseHook(ctx context.Context, c *gin.Context, handlerFn func(account *Account)) (context.Context, *RequestBodyReleaseHook) {
	if ctx == nil {
		ctx = context.Background()
	}
	hook := &RequestBodyReleaseHook{handlerFn: handlerFn}
	ctx = context.WithValue(ctx, requestBodyReleaseHookContextKey{}, hook)
	if c != nil {
		c.Set(requestBodyReleaseHookGinKey, hook)
	}
	return ctx, hook
}

// PushServiceRequestBodyRelease registers a service-frame release callback on
// the active hook and returns a cleanup function removing only that callback.
func PushServiceRequestBodyRelease(ctx context.Context, c *gin.Context, fn func(account *Account)) (context.Context, func()) {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return ctx, func() {}
	}
	hook := lookupRequestBodyReleaseHook(ctx, c)
	created := false
	if hook == nil {
		hook = &RequestBodyReleaseHook{}
		ctx = context.WithValue(ctx, requestBodyReleaseHookContextKey{}, hook)
		if c != nil {
			c.Set(requestBodyReleaseHookGinKey, hook)
		}
		created = true
	} else if ctx.Value(requestBodyReleaseHookContextKey{}) == nil {
		ctx = context.WithValue(ctx, requestBodyReleaseHookContextKey{}, hook)
	}

	hook.mu.Lock()
	hook.nextID++
	entryID := hook.nextID
	hook.serviceFns = append(hook.serviceFns, serviceBodyReleaseEntry{id: entryID, fn: fn})
	hook.mu.Unlock()

	return ctx, func() {
		hook.mu.Lock()
		for i := len(hook.serviceFns) - 1; i >= 0; i-- {
			if hook.serviceFns[i].id == entryID {
				hook.serviceFns = append(hook.serviceFns[:i], hook.serviceFns[i+1:]...)
				break
			}
		}
		hook.mu.Unlock()
		if created {
			hook.Clear(c)
		}
	}
}

func lookupRequestBodyReleaseHook(ctx context.Context, c *gin.Context) *RequestBodyReleaseHook {
	if ctx != nil {
		if hook, ok := ctx.Value(requestBodyReleaseHookContextKey{}).(*RequestBodyReleaseHook); ok && hook != nil {
			return hook
		}
	}
	if c != nil {
		if raw, ok := c.Get(requestBodyReleaseHookGinKey); ok {
			if hook, _ := raw.(*RequestBodyReleaseHook); hook != nil {
				return hook
			}
		}
	}
	return nil
}

// MarkStreamInputUsageObserved records that upstream streaming already reported
// input usage tokens.
func MarkStreamInputUsageObserved(ctx context.Context, c *gin.Context) {
	if hook := lookupRequestBodyReleaseHook(ctx, c); hook != nil {
		hook.inputUsageObserved.Store(true)
	}
}

// IsStreamInputUsageObserved reports whether upstream input usage was observed.
func IsStreamInputUsageObserved(ctx context.Context, c *gin.Context) bool {
	if hook := lookupRequestBodyReleaseHook(ctx, c); hook != nil {
		return hook.inputUsageObserved.Load()
	}
	return false
}

// TriggerRequestBodyRelease runs all registered release callbacks at most once,
// releases c.Request.Body if it implements Release(), and clears gin.Context
// body memos for mid-stream GC collection.
func TriggerRequestBodyRelease(ctx context.Context, c *gin.Context, account *Account) {
	if hook := lookupRequestBodyReleaseHook(ctx, c); hook != nil {
		hook.once.Do(func() {
			hook.mu.Lock()
			serviceFns := hook.serviceFns
			handlerFn := hook.handlerFn
			hook.serviceFns = nil
			hook.handlerFn = nil
			hook.mu.Unlock()

			for i := len(serviceFns) - 1; i >= 0; i-- {
				if serviceFns[i].fn != nil {
					serviceFns[i].fn(account)
				}
			}
			if handlerFn != nil {
				handlerFn(account)
			}
		})
	}
	if c != nil && c.Request != nil && c.Request.Body != nil {
		if releaser, ok := c.Request.Body.(interface{ Release() }); ok {
			releaser.Release()
		}
	}
	ReleaseRequestBodyReferencesForMidStream(c)
}

// Clear drops retained callbacks and detaches the hook from c.
func (h *RequestBodyReleaseHook) Clear(c *gin.Context) {
	if h != nil {
		h.mu.Lock()
		h.handlerFn = nil
		h.serviceFns = nil
		h.mu.Unlock()
	}
	if c != nil {
		if _, ok := c.Get(requestBodyReleaseHookGinKey); ok {
			c.Set(requestBodyReleaseHookGinKey, (*RequestBodyReleaseHook)(nil))
		}
	}
}
