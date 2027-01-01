package registry

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoginInput(t *testing.T) {
	for _, host := range []string{"registry.example", "registry:443", "127.0.0.1:5000", "docker.io", "ghcr.io"} {
		if !ValidHost(host) {
			t.Error(host)
		}
	}
	for _, host := range []string{"", "--help", "busybox", "user@example.org", "https://example.org", "example.org/abc", "example.org?x", "example.org:", "example.org:0", "example.org:01", "example.org:65536", "a..b", "registry.-name", "a.b.", "127.1", "1.2.3.999", "example.org\n", "UPPER.example"} {
		if ValidHost(host) {
			t.Error(host)
		}
	}
	l := Login{Username: rand.Text(), Password: rand.Text()}
	for _, invalid := range []Login{{}, {Username: l.Username}, {Password: l.Password}, {l.Username + ":", l.Password}, {l.Username, l.Password + "\n"}, {l.Username, strings.Repeat("x", 16385)}} {
		if invalid.Valid() {
			t.Error("accepted malformed login")
		}
	}
}
func TestRegistryAccounts(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "auth")
	a := Accounts{Dir: dir}
	initial, e := a.List()
	if e != nil || initial.Hosts == nil || len(initial.Hosts) != 0 {
		t.Fatal("empty store", e)
	}
	const host = "registry.example:5000"
	l := Login{rand.Text(), rand.Text()}
	v, e := a.Update("", host, &l)
	if e != nil || v.Revision == "" || !slices.Equal(v.Hosts, []string{host}) {
		t.Fatal(e)
	}
	info, e := os.Stat(dir)
	if e != nil || info.Mode().Perm() != 0700 {
		t.Fatal("unsafe directory")
	}
	view, _ := json.Marshal(v)
	for _, name := range []string{"accounts.key", "accounts.enc"} {
		path := filepath.Join(dir, name)
		info, e := os.Stat(path)
		if e != nil || info.Mode().Perm() != 0600 {
			t.Fatal("unsafe file")
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		for _, value := range []string{l.Username, l.Password} {
			if bytes.Contains(view, []byte(value)) || bytes.Contains(raw, []byte(value)) {
				t.Fatal("credentials exposed")
			}
		}
	}
	b := Accounts{Dir: dir}
	for _, other := range []string{"registry.example", "registry.example:5001", "sub.registry.example:5000", "registry.example.org:5000"} {
		if got, e := b.ForImage(other + "/team/app"); e != nil || got != nil {
			t.Fatal("host mismatch")
		}
	}
	if got, e := b.ForImage(host + "/team/app:latest"); e != nil || got == nil || *got != l {
		t.Fatal("reload")
	}
	next, e := b.Update(v.Revision, "other.example", &l)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Update(v.Revision, host, nil); !errors.Is(e, stale) {
		t.Fatal("stale logout")
	}
	l.Password = rand.Text()
	next, e = b.Update(next.Revision, host, &l)
	if e != nil {
		t.Fatal(e)
	}
	if got, e := a.ForImage(host + "/img"); e != nil || got == nil || *got != l {
		t.Fatal("replacement")
	}
	next, e = a.Update(next.Revision, host, nil)
	if e != nil || !slices.Equal(next.Hosts, []string{"other.example"}) {
		t.Fatal("logout")
	}
	if got, e := b.ForImage(host + "/img"); e != nil || got != nil {
		t.Fatal("still logged in")
	}
	path := filepath.Join(dir, "accounts.enc")
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	raw[len(raw)-1] ^= 1
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = b.ForImage(host + "/img"); !errors.Is(e, unreadable) {
		t.Fatal("ignored corruption")
	}
	if _, e = a.Update(next.Revision, host, &l); !errors.Is(e, unreadable) {
		t.Fatal("overwrote corruption")
	}
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if _, e = a.List(); !errors.Is(e, unreadable) {
		t.Fatal("missing encrypted file")
	}
}
func TestRegistryChallenge(t *testing.T) {
	for _, tc := range []struct {
		code   int
		header string
		want   error
	}{
		{401, `Basic realm="test"`, nil},
		{401, `Bearer realm="https://auth.example/token",service="registry.example"`, nil},
		{401, `Bearer realm="http://auth.example/token"`, noChallenge},
		{401, "", noChallenge}, {403, "", noChallenge}, {302, "", noChallenge}, {200, "", noChallenge}, {503, "", unavailable},
	} {
		h := http.Header{}
		h.Set("WWW-Authenticate", tc.header)
		if got := checkChallenge(&http.Response{StatusCode: tc.code, Header: h}); got != tc.want {
			t.Error(tc.code, got)
		}
	}
}
