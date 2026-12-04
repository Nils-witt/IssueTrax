package domain_test

import (
	"net/netip"
	"strconv"
	"strings"
	"testing"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func TestTailscaleModule(t *testing.T) {
	t.Parallel()

	const field = "modules[0].tailscale."

	tests := []struct {
		name   string
		params domain.TailscaleParams
		want   domain.Tailscale
		errs   map[string]string
	}{
		{
			name: "all fields, trimmed and normalized",
			params: domain.TailscaleParams{
				ControlServer: " HTTPS://HS.Example.org/ ", IP: " 100.64.0.7 ", Version: " 1.76.6 ", ExitNode: true,
				Routes: []string{" 10.0.0.0/24 ", "fd00::/64"},
			},
			want: domain.Tailscale{
				ControlServer: "https://hs.example.org", IP: netip.MustParseAddr("100.64.0.7"), Version: "1.76.6", ExitNode: true,
				Routes: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24"), netip.MustParsePrefix("fd00::/64")},
			},
		},
		{name: "empty", params: domain.TailscaleParams{}, want: domain.Tailscale{Routes: []netip.Prefix{}}},
		{
			name:   "IPv6 address and control server with port and path",
			params: domain.TailscaleParams{ControlServer: "http://10.0.0.5:8080/hs", IP: "FD7A:115C:A1E0::1"},
			want: domain.Tailscale{
				ControlServer: "http://10.0.0.5:8080/hs", IP: netip.MustParseAddr("fd7a:115c:a1e0::1"), Routes: []netip.Prefix{},
			},
		},
		{
			name:   "control server without scheme",
			params: domain.TailscaleParams{ControlServer: "hs.example.org"},
			errs:   map[string]string{field + "controlServer": domain.FieldInvalid},
		},
		{
			name:   "control server with other scheme",
			params: domain.TailscaleParams{ControlServer: "ftp://hs.example.org"},
			errs:   map[string]string{field + "controlServer": domain.FieldInvalid},
		},
		{
			name:   "control server with user info",
			params: domain.TailscaleParams{ControlServer: "https://ada@hs.example.org"},
			errs:   map[string]string{field + "controlServer": domain.FieldInvalid},
		},
		{
			name:   "control server with query",
			params: domain.TailscaleParams{ControlServer: "https://hs.example.org/?key=1"},
			errs:   map[string]string{field + "controlServer": domain.FieldInvalid},
		},
		{
			name:   "control server too long",
			params: domain.TailscaleParams{ControlServer: "https://hs.example.org/" + strings.Repeat("a", 500)},
			errs:   map[string]string{field + "controlServer": domain.FieldTooLong},
		},
		{
			name:   "invalid IP",
			params: domain.TailscaleParams{IP: "100.64.0.300"},
			errs:   map[string]string{field + "ip": domain.FieldInvalid},
		},
		{
			name:   "IP with prefix",
			params: domain.TailscaleParams{IP: "100.64.0.7/32"},
			errs:   map[string]string{field + "ip": domain.FieldInvalid},
		},
		{
			name:   "IP with zone",
			params: domain.TailscaleParams{IP: "fe80::1%eth0"},
			errs:   map[string]string{field + "ip": domain.FieldInvalid},
		},
		{
			name:   "version too long",
			params: domain.TailscaleParams{Version: strings.Repeat("1", 101)},
			errs:   map[string]string{field + "version": domain.FieldTooLong},
		},
		{
			name:   "route with host bits",
			params: domain.TailscaleParams{Routes: []string{"10.0.0.0/8", "10.0.0.1/24"}},
			errs:   map[string]string{field + "routes[1]": domain.FieldInvalid},
		},
		{
			name:   "route without prefix length",
			params: domain.TailscaleParams{Routes: []string{"10.0.0.0"}},
			errs:   map[string]string{field + "routes[0]": domain.FieldInvalid},
		},
		{
			name:   "duplicate route",
			params: domain.TailscaleParams{Routes: []string{"10.0.0.0/24", " 10.0.0.0/24"}},
			errs:   map[string]string{field + "routes[1]": domain.FieldInvalid},
		},
		{
			name:   "too many routes",
			params: domain.TailscaleParams{Routes: manyRoutes(domain.MaxTailscaleRoutes + 1)},
			errs:   map[string]string{field + "routes": domain.FieldTooLong},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			item, err := itemWith(domain.ModuleParams{Kind: domain.ModuleTailscale, Tailscale: &tt.params})
			wantFields(t, err, tt.errs)

			if err == nil && !item.Modules[0].Tailscale.Equal(tt.want) {
				t.Fatalf("tailscale = %+v, want %+v", *item.Modules[0].Tailscale, tt.want)
			}
		})
	}
}

func TestTailscaleModuleIsMulti(t *testing.T) {
	t.Parallel()

	p := validItem()
	p.Modules = []domain.ModuleParams{
		{Kind: domain.ModuleTailscale, Tailscale: &domain.TailscaleParams{IP: "100.64.0.10"}},
		{Kind: domain.ModuleTailscale, Primary: true, Tailscale: &domain.TailscaleParams{IP: "100.64.0.9"}},
		{Kind: domain.ModuleTailscale, Tailscale: &domain.TailscaleParams{IP: "100.64.0.2"}},
	}

	item, err := domain.NewStorageItem(p)
	if err != nil {
		t.Fatalf("NewStorageItem: %v", err)
	}

	var got []string
	for _, m := range item.Modules {
		got = append(got, m.Tailscale.IP.String())
	}

	if want := "100.64.0.9 100.64.0.2 100.64.0.10"; strings.Join(got, " ") != want {
		t.Fatalf("order = %v, want primary first, then by address: %s", got, want)
	}

	p.Modules[0].Primary = true

	_, err = domain.NewStorageItem(p)
	wantFields(t, err, map[string]string{"modules[1].primary": domain.FieldInvalid})
}

func TestTailscaleString(t *testing.T) {
	t.Parallel()

	ts := domain.Tailscale{
		ControlServer: "https://hs.example.org", IP: netip.MustParseAddr("100.64.0.7"), Version: "1.76.6", ExitNode: true,
		Routes: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24"), netip.MustParsePrefix("fd00::/64")},
	}

	want := "https://hs.example.org / 100.64.0.7 / 1.76.6 exit node routes 10.0.0.0/24,fd00::/64"
	if got := ts.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}

	if got, want := (domain.Tailscale{}).String(), " /  / "; got != want {
		t.Fatalf("empty String() = %q, want %q", got, want)
	}
}

func manyRoutes(n int) []string {
	out := make([]string, 0, n)
	for i := range n {
		out = append(out, "10."+strconv.Itoa(i)+".0.0/16")
	}

	return out
}
