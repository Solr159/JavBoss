package task

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

func TestMovieStageWaitsForCapacity(test *testing.T) {
	for _, outcome := range []string{"release", "cancel"} {
		test.Run(outcome, func(test *testing.T) {
			synctest.Test(test, func(test *testing.T) {
				ctx, cancel := context.WithCancel(test.Context())
				defer cancel()
				slots := make(chan struct{}, 1)
				slots <- struct{}{}
				started := make(chan struct{})
				done := make(chan error, 1)
				ran := false
				go func() {
					done <- runMovieStage(ctx, slots, started, func() error {
						ran = true
						return nil
					})
				}()
				synctest.Wait()
				select {
				case <-started:
					test.Fatal("reported execution before acquiring a slot")
				default:
				}
				if outcome == "cancel" {
					cancel()
					if err := <-done; !errors.Is(err, context.Canceled) || ran {
						test.Fatalf("canceled stage ran=%v err=%v", ran, err)
					}
					return
				}
				<-slots
				<-started
				if err := <-done; err != nil || !ran || len(slots) != 0 {
					test.Fatalf("released stage ran=%v slots=%d err=%v", ran, len(slots), err)
				}
			})
		})
	}
}
