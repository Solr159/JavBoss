package scrape

import (
	"context"
	"errors"
	"time"
)

type observerKey struct{}
type Attempt struct {
	Provider  string `json:"provider"`
	Code      string `json:"code"`
	CodeGroup string `json:"code_group,omitempty"`
	Cached    bool   `json:"cached,omitempty"`
	Status    string `json:"status"`
	Duration  int64  `json:"duration_ms"`
}

func WithObserver(ctx context.Context, fn func(Attempt)) context.Context {
	return context.WithValue(ctx, observerKey{}, fn)
}

func observe(ctx context.Context, provider Provider, code string, group codeGroup) func(*JavInfo, error, bool) {
	fn, ok := ctx.Value(observerKey{}).(func(Attempt))
	if !ok {
		return func(*JavInfo, error, bool) {}
	}
	start := time.Now()
	attempt := Attempt{Provider: provider.String(), Code: code, CodeGroup: string(group), Status: "running"}
	fn(attempt)
	return func(info *JavInfo, err error, fromCache bool) {
		switch {
		case errors.Is(err, ErrNotFound) || err == nil && info == nil:
			attempt.Status = "not_found"
		case err != nil:
			attempt.Status = "failed"
		case group.rejects(info):
			attempt.Status = "type_mismatch"
		default:
			attempt.Status = "success"
		}
		attempt.Cached = fromCache
		attempt.Duration = time.Since(start).Milliseconds()
		fn(attempt)
	}
}
