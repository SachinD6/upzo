package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func BenchmarkHTTPProbe(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	runner := NewRunner()
	task := model.CheckTask{
		MonitorID:  uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		Type:       model.MonitorHTTP,
		Target:     srv.URL,
		TimeoutMs:  2000,
		VerifyTLS:  true,
		Region:     "bench",
		Assertions: model.Assertions{StatusCodes: []int{200}},
	}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := runner.Execute(ctx, task)
		if !res.Ok {
			b.Fatalf("probe failed: %s", res.ErrorMessage)
		}
	}
}
