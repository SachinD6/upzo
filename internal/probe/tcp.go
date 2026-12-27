package probe

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

func (r *Runner) runTCP(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(dialCtx, "tcp", task.Target)
	elapsed := time.Since(start)
	res.LatencyMs = durationMs(elapsed)
	res.TCPMs = durationMs(elapsed)
	res.TTFBMs = res.TCPMs
	if err != nil {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("tcp dial %s: %v", task.Target, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	_ = conn.Close()
	res.Ok = true
	res.ErrorMessage = ""
	res.Meta = nil
}
