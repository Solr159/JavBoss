package task

import (
	"testing"

	"javboss/internal/models"
)

func TestRecordAttemptPreservesPublishedProgress(test *testing.T) {
	var step models.JavScrapeStep
	first := models.ScrapeAttempt{Provider: "avsox", Code: "ABC-001", Status: "running"}
	second := models.ScrapeAttempt{Provider: "javbus", Code: first.Code, Status: "running"}
	recordAttempt(&step, first)
	recordAttempt(&step, second)
	snapshot := step.Attempts

	completed := second
	completed.Status = "success"
	recordAttempt(&step, completed)
	if len(step.Attempts) != 2 || step.Attempts[0] != first || step.Attempts[1] != completed {
		test.Fatalf("unexpected attempts: %+v", step.Attempts)
	}
	if snapshot[1] != second {
		test.Fatalf("published attempt changed: %+v", snapshot[1])
	}
}

func TestRecordAttemptSeparatesLookupRules(t *testing.T) {
	var step models.JavScrapeStep
	first := models.ScrapeAttempt{Provider: "javbus", Code: "FUN-2048", CodeGroup: "censored", Status: "running"}
	second := first
	second.CodeGroup = "uncensored"
	recordAttempt(&step, first)
	recordAttempt(&step, second)
	second.Status = "not_found"
	second.Cached = true
	recordAttempt(&step, second)
	if len(step.Attempts) != 2 || step.Attempts[0] != first || step.Attempts[1] != second {
		t.Fatalf("unexpected attempts: %+v", step.Attempts)
	}
}
