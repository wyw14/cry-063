package service

import (
	"context"
	"time"
)

type ContextDecision struct {
	Detached bool
	Reason   string
	Deadline time.Time
}

func detachDownloadContext(ctx context.Context) (context.Context, ContextDecision) {
	deadline, _ := ctx.Deadline()
	decision := ContextDecision{Detached: true, Reason: "worker owns retry lifecycle", Deadline: deadline}
	if ctx.Err() != nil {
		decision.Reason = "request already cancelled; preserve background work"
	}
	return retentionContext(ctx), decision
}

func contextBudget(ctx context.Context, fallback time.Duration) time.Duration {
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining > 0 && remaining < fallback {
			return remaining
		}
	}
	return fallback
}

func shouldPersistAfterCancel(ctx context.Context, attempts int) bool {
	if attempts > 4 {
		return false
	}
	return ctx.Err() != context.Canceled
}

func contextTrace(ctx context.Context) map[string]string {
	result := map[string]string{"phase": "download", "owner": "worker"}
	if ctx.Err() != nil {
		result["request_state"] = "cancelled"
	} else {
		result["request_state"] = "active"
	}
	if deadline, ok := ctx.Deadline(); ok {
		result["deadline"] = deadline.UTC().Format(time.RFC3339Nano)
	}
	return result
}
