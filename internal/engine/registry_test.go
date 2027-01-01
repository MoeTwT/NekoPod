package engine

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestSingleRegistryAuthFile(t *testing.T) {
	host, user, secret := "registry.example", rand.Text(), rand.Text()
	for _, anon := range []bool{false, true} {
		if anon {
			user, secret = "", ""
		}
		f, e := registryFile(host, user, secret)
		if e != nil {
			t.Fatal(e)
		}
		var doc struct {
			Auths map[string]struct{ Auth string }
		}
		if json.NewDecoder(f).Decode(&doc) != nil || doc.Auths == nil {
			t.Fatal("invalid authfile")
		}
		if anon && len(doc.Auths) != 0 || !anon && (len(doc.Auths) != 1 || doc.Auths[host].Auth != base64.StdEncoding.EncodeToString([]byte(user+":"+secret))) {
			t.Fatal("wrong auth scope")
		}
		if _, e = f.WriteString("x"); e == nil {
			t.Fatal("unsealed")
		}
		f.Close()
	}
}
func TestRegistryProcessBoundary(t *testing.T) {
	t.Chdir(t.TempDir())
	host, user, secret := "registry.example", rand.Text(), rand.Text()
	script := `#!/bin/sh
set -eu
test "$2" = --authfile=/proc/self/fd/3
cat /proc/self/fd/3 | grep -q '"auth"'
printf '%s\n' "$@" >args
env >>args
cat /proc/self/fd/3 >&2
if test "$1" = login; then cat /proc/self/fd/3; else exit 1; fi
`
	if e := os.WriteFile("nekopod", []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	if out, e := RunRegistry(t.Context(), nil, []string{"login", "--tls-verify=true", host}, host, user, secret, "test-ca"); e != nil || out != "" {
		t.Fatal("login output")
	}
	raw, e := os.ReadFile("args")
	if e != nil || !strings.Contains(string(raw), "--cert-dir=test-ca\n--tls-verify=true") || strings.Contains(string(raw), user) || strings.Contains(string(raw), secret) {
		t.Fatal("argv or env exposure")
	}
	args := []string{"pull", "docker://" + host + "/team/app"}
	if _, e := RunRegistry(t.Context(), nil, args, "other.example", user, secret, ""); !errors.Is(e, ErrInvalid) {
		t.Fatal("host mismatch")
	}
	if out, e := RunRegistry(t.Context(), nil, args, host, user, secret, ""); e == nil || out != "" || strings.Contains(e.Error(), "auth") {
		t.Fatal("unfiltered output")
	}
}
func TestDistinctImages(t *testing.T) {
	a, b := "reg.example/app:1", "reg.example/app:2"
	rows := uniqueImages([]Image{{Id: "a", Names: []string{a}}, {Id: "a", Names: []string{a, b}}, {Id: "b"}})
	if len(rows) != 2 || !slices.Equal(rows[0].Names, []string{a, b}) || rows[1].Id != "b" {
		t.Fatal(rows)
	}
}
