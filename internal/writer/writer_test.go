package writer

import "testing"

func TestPercentile95(t *testing.T) {
	if got := percentile95(nil); got != 0 {
		t.Fatalf("empty p95=%v want 0", got)
	}
	if got := percentile95([]int{42}); got != 42 {
		t.Fatalf("single p95=%v want 42", got)
	}
	values := make([]int, 100)
	for i := range values {
		values[i] = i + 1
	}
	if got := percentile95(values); got != 95 {
		t.Fatalf("p95(1..100)=%v want 95", got)
	}
	if got := percentile95([]int{10, 1, 5}); got != 10 {
		t.Fatalf("small p95=%v want 10", got)
	}
}
