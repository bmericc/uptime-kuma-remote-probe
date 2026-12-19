package probe

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strconv"
	"time"
)

func checkTLS(ctx context.Context, s Spec) Result {
	port := s.Port
	if port == 0 {
		port = 443
	}
	if s.Address == "" {
		return Result{Message: "tls check needs Address"}
	}
	minDays := s.MinDays
	if minDays <= 0 {
		minDays = 7
	}
	d := &tls.Dialer{
		NetDialer: dialer(s),
		Config:    &tls.Config{ServerName: s.Address, InsecureSkipVerify: s.InsecureTLS, MinVersion: tls.VersionTLS12}, // #nosec G402 -- opt-in per monitor
	}
	start := time.Now()
	conn, err := d.DialContext(ctx, network("tcp", s.IPVersion), net.JoinHostPort(s.Address, strconv.Itoa(port)))
	lat := time.Since(start)
	if err != nil {
		return Result{Message: "tls handshake failed: " + err.Error(), Latency: lat}
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return Result{Message: "no peer certificate", Latency: lat}
	}
	leaf := certs[0]
	left := time.Until(leaf.NotAfter)
	days := int(left.Hours() / 24)
	if left < time.Duration(minDays)*24*time.Hour {
		return Result{Message: fmt.Sprintf("certificate expires in %d days (< %d), notAfter %s", days, minDays, leaf.NotAfter.UTC().Format(time.RFC3339)), Latency: lat}
	}
	return Result{Up: true, Message: fmt.Sprintf("certificate valid for %d more days (notAfter %s)", days, leaf.NotAfter.UTC().Format("2006-01-02")), Latency: lat}
}
