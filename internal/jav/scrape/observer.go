package scrape

import (
	"context"
	"errors"
	"time"
)

type observerKey struct{}
type Attempt struct {
	Provider string `json:"provider"`
	Code     string `json:"code"`
	Status   string `json:"status"`
	Duration int64  `json:"duration_ms"`
}

func WithObserver(ctx context.Context, fn func(Attempt)) context.Context {
	return context.WithValue(ctx, observerKey{}, fn)
}

func observe(ctx context.Context, p Provider, code string) func(*JavInfo, error) {
	fn, ok := ctx.Value(observerKey{}).(func(Attempt))
	if !ok {
		return func(*JavInfo, error) {}
	}
	start := time.Now()
	a := Attempt{Provider: p.String(), Code: code, Status: "running"}
	fn(a)
	return func(info *JavInfo, err error) {
		a.Status = "success"
		if errors.Is(err, ErrNotFound) || err == nil && info == nil {
			a.Status = "not_found"
		} else if err != nil {
			a.Status = "failed"
		}
		a.Duration = time.Since(start).Milliseconds()
		fn(a)
	}
}
