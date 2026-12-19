package probe

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

func checkDNS(ctx context.Context, s Spec) Result {
	if s.Address == "" {
		return Result{Message: "dns check needs Address"}
	}
	r := net.DefaultResolver
	if s.Resolver != "" {
		srv := s.Resolver
		if _, _, err := net.SplitHostPort(srv); err != nil {
			srv = net.JoinHostPort(srv, "53")
		}
		d := dialer(s) // Guard applies to the resolver address too
		r = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, n, _ string) (net.Conn, error) {
			return d.DialContext(ctx, n, srv)
		}}
	}
	rt := strings.ToUpper(strings.TrimSpace(s.RecordType))
	if rt == "" {
		rt = "A"
	}
	start := time.Now()
	var answers []string
	var err error
	switch rt {
	case "A", "AAAA":
		var ips []net.IP
		netw := "ip4"
		if rt == "AAAA" {
			netw = "ip6"
		}
		ips, err = r.LookupIP(ctx, netw, s.Address)
		for _, ip := range ips {
			answers = append(answers, ip.String())
		}
	case "CNAME":
		var c string
		c, err = r.LookupCNAME(ctx, s.Address)
		if err == nil {
			answers = []string{c}
		}
	case "MX":
		var mx []*net.MX
		mx, err = r.LookupMX(ctx, s.Address)
		for _, m := range mx {
			answers = append(answers, fmt.Sprintf("%d %s", m.Pref, m.Host))
		}
	case "NS":
		var ns []*net.NS
		ns, err = r.LookupNS(ctx, s.Address)
		for _, n := range ns {
			answers = append(answers, n.Host)
		}
	case "TXT":
		answers, err = r.LookupTXT(ctx, s.Address)
	default:
		return Result{Message: fmt.Sprintf("unsupported record type %q", rt)}
	}
	lat := time.Since(start)
	if err != nil {
		return Result{Message: fmt.Sprintf("%s lookup failed: %v", rt, err), Latency: lat}
	}
	if len(answers) == 0 {
		return Result{Message: rt + " lookup returned no records", Latency: lat}
	}
	if s.Expect != "" {
		found := false
		for _, a := range answers {
			if strings.Contains(a, s.Expect) {
				found = true
				break
			}
		}
		if !found {
			return Result{Message: fmt.Sprintf("%s answers %v do not contain %q", rt, answers, s.Expect), Latency: lat}
		}
	}
	return Result{Up: true, Message: fmt.Sprintf("%s: %s", rt, strings.Join(answers, ", ")), Latency: lat}
}
