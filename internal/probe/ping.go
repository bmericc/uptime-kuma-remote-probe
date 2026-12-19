package probe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// checkPing sends Count ICMP echo requests and reports average RTT and loss.
// It first tries a raw socket (needs CAP_NET_RAW or root) and falls back to an
// unprivileged datagram ICMP socket (needs net.ipv4.ping_group_range on Linux).
func checkPing(ctx context.Context, s Spec) Result {
	if s.Address == "" {
		return Result{Message: "ping check needs Address"}
	}
	count := s.Count
	if count <= 0 {
		count = 3
	}
	if count > 20 {
		count = 20
	}
	maxLoss := s.MaxLoss
	if maxLoss <= 0 || maxLoss > 100 {
		maxLoss = 100
	}
	ip, err := resolveIP(ctx, s.Address, s.IPVersion)
	if err != nil {
		return Result{Message: "resolve failed: " + err.Error()}
	}
	if err := s.Guard.CheckIP(ip); err != nil {
		return Result{Message: "blocked by security policy: " + err.Error()}
	}
	is6 := ip.To4() == nil
	rtts, err := pingIP(ctx, ip, is6, count, perPacketTimeout(s.Timeout, count))
	if err != nil {
		return Result{Message: "icmp error: " + err.Error()}
	}
	recv := len(rtts)
	loss := (count - recv) * 100 / count
	if recv == 0 {
		return Result{Message: fmt.Sprintf("no reply from %s, packet loss 100%%", ip)}
	}
	var sum time.Duration
	for _, r := range rtts {
		sum += r
	}
	avg := sum / time.Duration(recv)
	msg := fmt.Sprintf("%s rtt avg %.2fms, packet loss %d%% (%d/%d)", ip, float64(avg)/float64(time.Millisecond), loss, recv, count)
	if loss > maxLoss {
		return Result{Message: msg + " exceeds MaxLoss", Latency: avg}
	}
	return Result{Up: true, Message: msg, Latency: avg}
}

func perPacketTimeout(total time.Duration, count int) time.Duration {
	t := total / time.Duration(count+1)
	if t < 500*time.Millisecond {
		t = 500 * time.Millisecond
	}
	if t > 3*time.Second {
		t = 3 * time.Second
	}
	return t
}

func resolveIP(ctx context.Context, host string, ipv int) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		if ipv == 4 && ip.To4() == nil || ipv == 6 && ip.To4() != nil {
			return nil, fmt.Errorf("%s is not an IPv%d address", host, ipv)
		}
		return ip, nil
	}
	n := "ip"
	if ipv == 4 {
		n = "ip4"
	} else if ipv == 6 {
		n = "ip6"
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, n, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("no addresses")
	}
	return ips[0], nil
}

func pingIP(ctx context.Context, ip net.IP, is6 bool, count int, perPkt time.Duration) ([]time.Duration, error) {
	proto, listenNet, raw := 1, "ip4:icmp", true
	listenAddr := "0.0.0.0"
	if is6 {
		proto, listenNet, listenAddr = 58, "ip6:ipv6-icmp", "::"
	}
	conn, err := icmp.ListenPacket(listenNet, listenAddr)
	if err != nil { // fall back to unprivileged datagram sockets
		raw = false
		listenNet = "udp4"
		if is6 {
			listenNet = "udp6"
		}
		conn, err = icmp.ListenPacket(listenNet, listenAddr)
		if err != nil {
			return nil, fmt.Errorf("cannot open ICMP socket (need CAP_NET_RAW or net.ipv4.ping_group_range): %w", err)
		}
	}
	defer conn.Close()
	var dst net.Addr = &net.IPAddr{IP: ip}
	if !raw {
		dst = &net.UDPAddr{IP: ip}
	}
	id := os.Getpid() & 0xffff
	payload := []byte("uptime-kuma-remote-probe-go")
	var rtts []time.Duration
	for seq := 1; seq <= count; seq++ {
		if ctx.Err() != nil {
			break
		}
		var typ icmp.Type = ipv4.ICMPTypeEcho
		if is6 {
			typ = ipv6.ICMPTypeEchoRequest
		}
		msg := icmp.Message{Type: typ, Code: 0, Body: &icmp.Echo{ID: id, Seq: seq, Data: payload}}
		b, err := msg.Marshal(nil)
		if err != nil {
			return rtts, err
		}
		start := time.Now()
		if _, err := conn.WriteTo(b, dst); err != nil {
			continue
		}
		deadline := start.Add(perPkt)
		_ = conn.SetReadDeadline(deadline)
		buf := make([]byte, 1500)
		for {
			n, _, err := conn.ReadFrom(buf)
			if err != nil {
				break // timeout => lost
			}
			rm, err := icmp.ParseMessage(proto, buf[:n])
			if err != nil {
				continue
			}
			echo, ok := rm.Body.(*icmp.Echo)
			if !ok || (rm.Type != ipv4.ICMPTypeEchoReply && rm.Type != ipv6.ICMPTypeEchoReply) {
				continue
			}
			if echo.Seq != seq || !bytes.Equal(echo.Data, payload) {
				continue
			}
			if raw && echo.ID != id {
				continue
			}
			rtts = append(rtts, time.Since(start))
			break
		}
		if seq < count {
			select {
			case <-time.After(200 * time.Millisecond):
			case <-ctx.Done():
			}
		}
	}
	return rtts, nil
}
