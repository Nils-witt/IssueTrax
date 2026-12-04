package domain

import (
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

// Tailscale limits.
const (
	maxControlServerBytes = 512
	// MaxTailscaleRoutes bounds the subnet routes one node advertises.
	MaxTailscaleRoutes = 100
)

// Tailscale is a device's membership in a tailnet: the payload of a
// ModuleTailscale module. A device may be in several tailnets, so an item
// may carry the module more than once. Every field may be empty.
type Tailscale struct {
	// ControlServer is the coordination server's http(s) URL, e.g. a
	// Headscale instance; empty means Tailscale's own.
	ControlServer string
	// IP is the node's tailnet address; invalid (zero) when unknown.
	IP netip.Addr
	// Version is the client version, e.g. "1.76.6".
	Version string
	// ExitNode reports whether the node offers itself as an exit node.
	ExitNode bool
	// Routes are the distinct subnet routes the node advertises, in input
	// order, each without host bits.
	Routes []netip.Prefix
}

// Equal reports whether t and o are the same tailnet membership.
func (t Tailscale) Equal(o Tailscale) bool {
	return t.ControlServer == o.ControlServer && t.IP == o.IP && t.Version == o.Version && t.ExitNode == o.ExitNode &&
		slices.Equal(t.Routes, o.Routes)
}

// String describes t in one line, for the audit log.
func (t Tailscale) String() string {
	var b strings.Builder

	ip := ""
	if t.IP.IsValid() {
		ip = t.IP.String()
	}

	b.WriteString(strings.Join([]string{t.ControlServer, ip, t.Version}, " / "))

	if t.ExitNode {
		b.WriteString(" exit node")
	}

	if len(t.Routes) > 0 {
		routes := make([]string, 0, len(t.Routes))
		for _, r := range t.Routes {
			routes = append(routes, r.String())
		}

		b.WriteString(" routes " + strings.Join(routes, ","))
	}

	return b.String()
}

// TailscaleParams is unvalidated input for a Tailscale module.
type TailscaleParams struct {
	ControlServer string
	IP            string
	Version       string
	ExitNode      bool
	Routes        []string
}

func checkTailscale(f fieldErrors, field string, p TailscaleParams) Tailscale {
	return Tailscale{
		ControlServer: checkControlServer(f, field+".controlServer", p.ControlServer),
		IP:            checkAnyAddr(f, field+".ip", p.IP),
		Version:       checkOptionalText(f, field+".version", p.Version, maxShortTextRunes),
		ExitNode:      p.ExitNode,
		Routes:        checkRoutes(f, field+".routes", p.Routes),
	}
}

// checkControlServer trims s and checks it is empty or an absolute http(s)
// URL without credentials, query or fragment. A lone trailing slash is
// dropped and scheme and host are lower-cased.
func checkControlServer(f fieldErrors, field, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	if len(s) > maxControlServerBytes {
		f.add(field, FieldTooLong)
		return s
	}

	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		f.add(field, FieldInvalid)
		return s
	}

	u.Host = strings.ToLower(u.Host)
	if u.Path == "/" {
		u.Path = ""
	}

	return u.String()
}

// checkAnyAddr parses s as an optional IPv4 or IPv6 address without a zone;
// IPv4-mapped IPv6 addresses are rejected. Empty s gives the zero address.
func checkAnyAddr(f fieldErrors, field, s string) netip.Addr {
	s = strings.TrimSpace(s)
	if s == "" {
		return netip.Addr{}
	}

	addr, err := netip.ParseAddr(s)
	if err != nil || addr.Zone() != "" || addr.Is4In6() {
		f.add(field, FieldInvalid)
		return netip.Addr{}
	}

	return addr
}

// checkRoutes parses subnet routes in CIDR notation. A route with host bits
// set, an IPv4-mapped IPv6 route or a repeated route is invalid.
func checkRoutes(f fieldErrors, field string, routes []string) []netip.Prefix {
	if len(routes) > MaxTailscaleRoutes {
		f.add(field, FieldTooLong)
		return []netip.Prefix{}
	}

	out := make([]netip.Prefix, 0, len(routes))

	for i, s := range routes {
		at := fmt.Sprintf("%s[%d]", field, i)

		route, err := netip.ParsePrefix(strings.TrimSpace(s))

		switch {
		case err != nil || route.Addr().Is4In6() || route != route.Masked():
			f.add(at, FieldInvalid)
		case slices.Contains(out, route):
			f.add(at, FieldInvalid)
		default:
			out = append(out, route)
		}
	}

	return out
}
