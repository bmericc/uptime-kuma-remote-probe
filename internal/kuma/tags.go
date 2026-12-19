package kuma

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bmericc/uptime-kuma-remote-probe/internal/probe"
)

// Tag is a Kuma monitor tag as delivered in the monitor list.
type Tag struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// tagMap returns lower-cased tag name -> all values.
func tagMap(tags []Tag) map[string][]string {
	m := map[string][]string{}
	for _, t := range tags {
		k := strings.ToLower(strings.TrimSpace(t.Name))
		m[k] = append(m[k], strings.TrimSpace(t.Value))
	}
	return m
}

func first(m map[string][]string, k string) string {
	if v := m[k]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// Assigned reports whether the monitor carries a Probe tag naming probeName.
// ambiguous is true when the monitor names several different probes (or the
// same probe name with other names): such a monitor would be updated by more
// than one POP, so it is refused. Use one monitor per POP.
func Assigned(tags []Tag, probeName string) (assigned, ambiguous bool) {
	vals := tagMap(tags)["probe"]
	if len(vals) == 0 {
		return false, false
	}
	distinct := map[string]bool{}
	for _, v := range vals {
		distinct[v] = true
	}
	if !distinct[probeName] {
		return false, false
	}
	return true, len(distinct) > 1
}

// ParseSpec converts monitor tags into a probe.Spec.
//
// Tag contract (names are case-insensitive, compatible with the reference
// project's tags): Type, Address, Port, Method, Keyword, CertificateExpiration,
// IgnoreSSL. Extensions: ExpectedStatus, IPVersion, Timeout, Count, MaxLoss,
// Resolver, RecordType, Expect.
func ParseSpec(tags []Tag, defTimeout time.Duration) (probe.Spec, error) {
	m := tagMap(tags)
	typ := strings.ToLower(first(m, "type"))
	s := probe.Spec{Timeout: defTimeout}
	switch typ {
	case "http", "https":
		s.Type = probe.TypeHTTP
	case "tcp":
		s.Type = probe.TypeTCP
	case "ping", "icmp":
		s.Type = probe.TypePing
	case "dns":
		s.Type = probe.TypeDNS
	case "certificate", "tls":
		s.Type = probe.TypeTLS
	case "":
		return s, fmt.Errorf("missing Type tag")
	default:
		return s, fmt.Errorf("unsupported Type %q (supported: Http, Tcp, Ping, Dns, Certificate)", first(m, "type"))
	}
	s.Address = first(m, "address")
	if s.Address == "" {
		return s, fmt.Errorf("missing Address tag")
	}
	// Certificate monitors historically take a URL (reference project); accept it.
	if s.Type == probe.TypeTLS {
		if u, err := url.Parse(s.Address); err == nil && u.Host != "" && strings.Contains(s.Address, "://") {
			s.Address = u.Hostname()
			if p := u.Port(); p != "" && first(m, "port") == "" {
				n, _ := strconv.Atoi(p)
				s.Port = n
			}
		}
	}
	var err error
	if p := first(m, "port"); p != "" {
		if s.Port, err = strconv.Atoi(p); err != nil || s.Port < 1 || s.Port > 65535 {
			return s, fmt.Errorf("invalid Port %q", p)
		}
	}
	s.Method = first(m, "method")
	s.Keyword = first(m, "keyword")
	s.ExpectedStatus = first(m, "expectedstatus")
	if v := first(m, "ignoressl"); v != "" {
		if s.InsecureTLS, err = strconv.ParseBool(strings.ToLower(v)); err != nil {
			return s, fmt.Errorf("invalid IgnoreSSL %q", v)
		}
	}
	if v := first(m, "certificateexpiration"); v != "" {
		if s.MinDays, err = strconv.Atoi(v); err != nil || s.MinDays < 0 {
			return s, fmt.Errorf("invalid CertificateExpiration %q", v)
		}
	}
	if v := first(m, "ipversion"); v != "" {
		if s.IPVersion, err = strconv.Atoi(v); err != nil || (s.IPVersion != 4 && s.IPVersion != 6) {
			return s, fmt.Errorf("invalid IPVersion %q (4 or 6)", v)
		}
	}
	if v := first(m, "timeout"); v != "" {
		sec, err := strconv.Atoi(v)
		if err != nil || sec < 1 || sec > 300 {
			return s, fmt.Errorf("invalid Timeout %q (seconds 1-300)", v)
		}
		s.Timeout = time.Duration(sec) * time.Second
	}
	if v := first(m, "count"); v != "" {
		if s.Count, err = strconv.Atoi(v); err != nil || s.Count < 1 || s.Count > 20 {
			return s, fmt.Errorf("invalid Count %q (1-20)", v)
		}
	}
	if v := first(m, "maxloss"); v != "" {
		if s.MaxLoss, err = strconv.Atoi(v); err != nil || s.MaxLoss < 0 || s.MaxLoss > 100 {
			return s, fmt.Errorf("invalid MaxLoss %q (0-100)", v)
		}
	}
	s.Resolver = first(m, "resolver")
	s.RecordType = first(m, "recordtype")
	s.Expect = first(m, "expect")
	return s, nil
}
