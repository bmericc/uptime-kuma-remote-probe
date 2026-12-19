package probe

import (
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// DefaultBlockedCIDRs are always blocked unless explicitly overridden: cloud
// metadata endpoints and link-local space.
var DefaultBlockedCIDRs = []string{"169.254.0.0/16", "fd00:ec2::254/128", "100.100.100.200/32", "fe80::/10"}

// Guard restricts which addresses checks may connect to. It is enforced at
// connect time on the RESOLVED address (net.Dialer.Control), so it also covers
// HTTP redirects and DNS rebinding.
type Guard struct {
	AllowPrivate bool // allow RFC1918/ULA/loopback targets (default true; a POP usually monitors its own LAN)
	Allowed      []netip.Prefix
	Blocked      []netip.Prefix
	MaxRedirects int   // 0 => 10
	MaxBody      int64 // 0 => 1 MiB
}

// NewGuard builds a Guard from CIDR strings.
func NewGuard(allowPrivate bool, allowed, blocked []string, maxRedirects int, maxBody int64) (*Guard, error) {
	g := &Guard{AllowPrivate: allowPrivate, MaxRedirects: maxRedirects, MaxBody: maxBody}
	if len(blocked) == 0 {
		blocked = DefaultBlockedCIDRs
	}
	for _, c := range allowed {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("allowed_cidrs: %w", err)
		}
		g.Allowed = append(g.Allowed, p)
	}
	for _, c := range blocked {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("blocked_cidrs: %w", err)
		}
		g.Blocked = append(g.Blocked, p)
	}
	return g, nil
}

// CheckIP returns an error when ip may not be contacted.
func (g *Guard) CheckIP(ip net.IP) error {
	if g == nil {
		return nil
	}
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return fmt.Errorf("invalid address")
	}
	a = a.Unmap()
	for _, p := range g.Blocked {
		if p.Contains(a) {
			return fmt.Errorf("address %s is in blocked CIDR %s", a, p)
		}
	}
	if len(g.Allowed) > 0 {
		for _, p := range g.Allowed {
			if p.Contains(a) {
				return nil
			}
		}
		return fmt.Errorf("address %s is not in allowed_cidrs", a)
	}
	if !g.AllowPrivate && (a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified()) {
		return fmt.Errorf("address %s is a private/local address (security.allow_private_networks=false)", a)
	}
	return nil
}

// control is a net.Dialer.Control hook.
func (g *Guard) control(_, address string, _ syscall.RawConn) error {
	if g == nil {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	return g.CheckIP(net.ParseIP(host))
}

func (g *Guard) maxBody() int64 {
	if g == nil || g.MaxBody <= 0 {
		return maxBody
	}
	return g.MaxBody
}

func (g *Guard) maxRedirects() int {
	if g == nil || g.MaxRedirects <= 0 {
		return 10
	}
	return g.MaxRedirects
}
