package probe

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"
)

func checkTCP(ctx context.Context, s Spec) Result {
	if s.Address == "" || s.Port <= 0 || s.Port > 65535 {
		return Result{Message: "tcp check needs Address and Port 1-65535"}
	}
	addr := net.JoinHostPort(s.Address, strconv.Itoa(s.Port))
	start := time.Now()
	c, err := dialer(s).DialContext(ctx, network("tcp", s.IPVersion), addr)
	lat := time.Since(start)
	if err != nil {
		return Result{Message: "connect failed: " + err.Error(), Latency: lat}
	}
	_ = c.Close()
	return Result{Up: true, Message: fmt.Sprintf("connected to %s", addr), Latency: lat}
}
