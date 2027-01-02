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

func TestPushProcessBoundary(t *testing.T) {
	t.Chdir(t.TempDir())
	const host = "registry.example"
	const dst = host + "/team/probe:v2"
	source, user, pass := strings.Repeat("a", 64), rand.Text(), rand.Text()
	push := func(src, target string) (string, error) {
		return PushImage(t.Context(), src, target, host, user, pass, "private-ca", "")
	}
	for _, bad := range [][2]string{{"--help", dst}, {source[:12], dst}, {source, "elsewhere.example/team/app:v1"}, {source, host + "/app"}, {source, host + "/app@sha256:" + source}} {
		if _, e := push(bad[0], bad[1]); !errors.Is(e, ErrInvalid) {
			t.Fatal("unsafe push accepted")
		}
	}
	script := `#!/bin/sh
set -eu
echo "$@" >args
env >>args
test "$1" = push
test "$2" = --authfile=/proc/self/fd/3
test "$3" = --digestfile=/proc/self/fd/4
test "$4" = --quiet
test "$5" = --tls-verify=true
test "$6" = --retry=0
test "$7" = --cert-dir=private-ca
test "$9" = docker://registry.example/team/probe:v2
grep -q registry.example /proc/self/fd/3
cat /proc/self/fd/3 >&2
cat /proc/self/fd/3
`
	for _, tc := range []struct {
		body string
		want error
	}{
		{"exit 1", ErrPushFailed}, {"exit 0", ErrPushDigest}, {`printf 'sha256:%s!' "$8" >&4`, ErrPushDigest}, {`printf 'sha256:%s' "$8" >&4`, nil},
	} {
		if e := os.WriteFile("nekopod", []byte(script+tc.body), 0700); e != nil {
			t.Fatal(e)
		}
		d, e := push(source, dst)
		if e != tc.want || e == nil && d != "sha256:"+source || e != nil && d != "" {
			t.Fatal("unexpected push result")
		}
		raw, e := os.ReadFile("args")
		if e != nil || strings.Contains(string(raw), user) || strings.Contains(string(raw), pass) {
			t.Fatal("credentials in argv/env")
		}
	}
}
