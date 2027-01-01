package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func profile(name string) Profile {
	return Profile{Name: name, Endpoint: "http://" + name + ".example:8080", Timeout: 20}
}

func TestPrivatePolicy(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "data")}
	c := Change{Create: true, Profile: profile("alpha"), Username: "sample-user", Password: "test-only-@credential"}
	v, e := s.Update("", c, false)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	raw, e := os.ReadFile(filepath.Join(s.Dir, "pull.enc"))
	if e != nil {
		t.Fatal(e)
	}
	for _, value := range []string{c.Username, c.Password} {
		if bytes.Contains(b, []byte(value)) || bytes.Contains(raw, []byte(value)) {
			t.Fatal("credential disclosed")
		}
	}
	if !v.Profiles[0].Authenticated {
		t.Fatal("lost account")
	}
	for _, n := range []string{"pull.enc", "pull.key"} {
		if st, e := os.Stat(filepath.Join(s.Dir, n)); e != nil || st.Mode().Perm() != 0600 {
			t.Fatal(n)
		}
	}
	if _, e = s.Update("", c, false); e == nil {
		t.Fatal("stale write")
	}
	p, e := s.Read()
	if e != nil {
		t.Fatal(e)
	}
	a, e := p.Route("@alpha", "example.org/img", "")
	if e != nil || !strings.Contains(a[0].Address, "%40credential@") {
		t.Fatal("auth missing")
	}
	c.Create = false
	c.Username = ""
	c.Password = ""
	c.Profile.Endpoint = "https://different.example:443"
	if _, e = s.Update(v.Revision, c, false); e == nil {
		t.Fatal("moved credentials to new endpoint")
	}
	c.Forget = true
	v, e = s.Update(v.Revision, c, false)
	if e != nil || v.Profiles[0].Authenticated {
		t.Fatal("clear", e)
	}
	raw[0] ^= 1
	if e = os.WriteFile(filepath.Join(s.Dir, "pull.enc"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Read(); e == nil {
		t.Fatal("accepted corrupt policy")
	}
	if _, e = s.Update(v.Revision, c, false); e == nil {
		t.Fatal("overwrote corrupt policy")
	}
}

func TestRouting(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	a, b, c := profile("global"), profile("registry"), profile("project")
	a.Default = true
	a.Bypass = []string{"local.test"}
	b.Registries = []string{"ghcr.io"}
	b.Backup = a.Name
	c.Projects = []string{"app"}
	var v View
	for _, p := range []Profile{a, b, c} {
		var e error
		v, e = s.Update(v.Revision, Change{Profile: p, Create: true}, false)
		if e != nil {
			t.Fatal(e)
		}
	}
	p, e := s.Read()
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		choice, image, project, want string
		count                        int
	}{
		{"", "ghcr.io/foo", "", b.Endpoint, 2}, {"", "ghcr.io/foo", "app", c.Endpoint, 1}, {"", "docker.io/foo", "", a.Endpoint, 1},
		{"@global", "ghcr.io/foo", "app", a.Endpoint, 1}, {"@direct", "ghcr.io/foo", "app", "", 1}, {"", "local.test/b", "", "", 1},
		{"socks5h://one.test:1000", "ghcr.io/foo", "app", "socks5h://one.test:1000", 1},
	} {
		got, e := p.Route(test.choice, test.image, test.project)
		if e != nil || len(got) != test.count || got[0].Address != test.want {
			t.Fatal(test, e)
		}
	}
	if _, e = p.Route("@missing", "ghcr.io/foo", ""); e == nil {
		t.Fatal("missing profile")
	}
	if _, e = p.Route("@global", "127.0.0.1:5000/foo", ""); e == nil {
		t.Fatal("loopback bypass")
	}
	if _, e = s.Update(v.Revision, Change{Profile: a}, true); e == nil {
		t.Fatal("deleted backup")
	}
	if _, e = s.Update(v.Revision, Change{Profile: Profile{Name: "other", Timeout: 30, Endpoint: "http://user:pass@example.org:80"}, Create: true}, false); e == nil {
		t.Fatal("embedded credentials")
	}
}
func TestProxyRejectDoesNotLeak(t *testing.T) {
	seen := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Method == "CONNECT" && r.Host == "registry-1.docker.io:443" && r.Header.Get("Proxy-Authorization") != ""
		w.WriteHeader(407)
	}))
	defer server.Close()
	v := profile("one")
	v.Endpoint = server.URL
	p := Policy{View: View{Profiles: []Profile{v}}, Accounts: map[string]account{"one": {"test-user", "test-only"}}}
	_, e := p.Test(t.Context(), "one")
	if e == nil || strings.Contains(e.Error(), "test-") {
		t.Fatal("unexpected proxy failure message")
	}
	select {
	case ok := <-seen:
		if !ok {
			t.Fatal("wrong destination or missing authentication")
		}
	default:
		t.Fatal("proxy was bypassed")
	}
}

func TestRegistryRules(t *testing.T) {
	for _, r := range []string{"docker.io", "localhost:5000", "example.org:443"} {
		if !validRegistry(r) {
			t.Fatal(r)
		}
	}
	for _, r := range []string{"docker", "https://docker.io", "docker.io/library", "docker..io", "*.example.org", "registry:0", "registry:65536"} {
		if validRegistry(r) {
			t.Fatal(r)
		}
	}
}
