package openaivideo

import "context"

// LocalBridge shares subprocess and disk quotas across requests. Avoid starting
// subprocesses (including probes) on installations that only relay uploads.
func (s *Store) LocalBridge(cfg FFmpegBridgeConfig) *FFmpegBridge {
	s.bridgeOnce.Do(func() {
		b := NewFFmpegBridge(cfg)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopped {
			_ = b.Close()
			return
		}
		s.bridge = b
	})
	return s.bridge
}

// WithoutFile prevents expanded requests from re-entering the native upload path.
func WithoutFile(ctx context.Context) context.Context {
	return context.WithValue(ctx, fileKey{}, stagedFile{})
}
func ModerateFrames(ctx context.Context, frames []string) error {
	if fn := frameModeratorFromContext(ctx); fn != nil && len(frames) > 0 {
		return fn(ctx, frames)
	}
	return ctx.Err()
}
