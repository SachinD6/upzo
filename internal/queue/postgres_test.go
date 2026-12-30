package queue

import (
	"context"
	"strings"
	"testing"
)

func TestPostgresQueueTimingAndClaimToken(t *testing.T) {
	if pgStaleLockAfter <= pgHandlerTimeout {
		t.Fatalf("pgStaleLockAfter (%s) must be strictly greater than pgHandlerTimeout (%s)", pgStaleLockAfter, pgHandlerTimeout)
	}
	t1 := newClaimToken("worker-a")
	t2 := newClaimToken("worker-a")
	if !strings.HasPrefix(t1, "worker-a:") || !strings.HasPrefix(t2, "worker-a:") {
		t.Fatalf("claim tokens missing workerID prefix: %q, %q", t1, t2)
	}
	if t1 == t2 {
		t.Fatalf("expected unique claim tokens per poll, both were %q", t1)
	}
}

func TestPostgresQueueShouldReleaseOnError(t *testing.T) {
	q := NewPostgresQueue(nil, "worker-a", 0)
	if q.shouldReleaseOnError(context.Background()) {
		t.Fatal("active queue with live context should not release on arbitrary handler error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !q.shouldReleaseOnError(ctx) {
		t.Fatal("canceled context must trigger clean release instead of burning attempts")
	}

	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	if !q.shouldReleaseOnError(context.Background()) {
		t.Fatal("closed queue must trigger clean release instead of burning attempts")
	}
}
