package httpapi_test

import (
	"net/http"
	"slices"
	"testing"
)

type tailscaleJSON struct {
	ControlServer string   `json:"controlServer"`
	IP            string   `json:"ip"`
	Version       string   `json:"version"`
	ExitNode      bool     `json:"exitNode"`
	Routes        []string `json:"routes"`
}

func TestStorageItems_TailscaleModules(t *testing.T) {
	t.Parallel()

	env, c, shelf, typ := itemEnv(t)

	item := env.createStorageItem(t, c, `{"assetTag":"TS-1","name":"Gateway","storageId":"`+shelf.ID+`","typeId":"`+typ.ID+
		`","usable":true,"modules":[`+
		`{"kind":"tailscale","tailscale":{"ip":"100.64.0.9"}},`+
		`{"kind":"tailscale","primary":true,"tailscale":{"controlServer":" https://HS.example.org/ ","ip":"100.64.0.7",`+
		`"version":"1.76.6","exitNode":true,"routes":["10.0.0.0/24","fd00::/64"]}}]}`)

	wantCreatedTailscale(t, item)

	r := env.do(t, c, http.MethodPost, "/api/storage-items", `{"assetTag":"TS-2","name":"x","storageId":"`+shelf.ID+
		`","typeId":"`+typ.ID+`","usable":true,"modules":[{"kind":"tailscale","tailscale":{"routes":["10.0.0.1/24"]}}]}`)
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid route = %d %s", r.status, r.body)
	}

	var body struct {
		Error struct {
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	r.json(t, &body)

	if body.Error.Fields["modules[0].tailscale.routes[0]"] != "invalid" {
		t.Fatalf("invalid route fields = %v", body.Error.Fields)
	}
}

// wantCreatedTailscale checks the item TestStorageItems_TailscaleModules
// creates: the primary node first, then the other.
func wantCreatedTailscale(t *testing.T, item storageItemJSON) {
	t.Helper()

	if len(item.Modules) != 2 || item.Modules[0].Kind != "tailscale" || !item.Modules[0].Primary || item.Modules[1].Primary {
		t.Fatalf("created = %+v", item.Modules)
	}

	want := tailscaleJSON{ControlServer: "https://hs.example.org", IP: "100.64.0.7", Version: "1.76.6", ExitNode: true}
	if ts := item.Modules[0].Tailscale; ts == nil || !equalTailscale(*ts, want, []string{"10.0.0.0/24", "fd00::/64"}) {
		t.Fatalf("created primary tailscale = %+v", item.Modules[0].Tailscale)
	}

	if ts := item.Modules[1].Tailscale; ts == nil || ts.Routes == nil || !equalTailscale(*ts, tailscaleJSON{IP: "100.64.0.9"}, []string{}) {
		t.Fatalf("created second tailscale = %+v", item.Modules[1].Tailscale)
	}
}

// equalTailscale reports whether got has want's fields and routes.
func equalTailscale(got, want tailscaleJSON, routes []string) bool {
	return slices.Equal(got.Routes, routes) && got.ControlServer == want.ControlServer && got.IP == want.IP &&
		got.Version == want.Version && got.ExitNode == want.ExitNode
}
