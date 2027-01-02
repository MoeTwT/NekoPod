package engine

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestImagePorts(t *testing.T) {
	t.Chdir(t.TempDir())
	target := strings.Repeat("a", 64)
	const script = `#!/bin/sh
set -eu
test "$#" -eq 5
test "$1 $2 $3 $4" = 'image inspect --format {{json .Config.ExposedPorts}}'
test "$5" = 'TARGET'
cat ports
`
	if err := os.WriteFile("nekopod", []byte(strings.Replace(script, "TARGET", target, 1)), 0700); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "-a", target[:12], "sha256:" + target, target + "/tag"} {
		if _, e := ImagePorts(t.Context(), invalid); !errors.Is(e, ErrInvalid) {
			t.Fatal("accepted invalid target")
		}
	}
	check := func(body string, want []string) {
		t.Helper()
		if e := os.WriteFile("ports", []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		got, e := ImagePorts(t.Context(), target)
		if e != nil || got == nil || !slices.Equal(got, want) {
			t.Fatal(got, e)
		}
	}
	check("null", []string{})
	check(`{"80/tcp":{},"0/tcp":{},"65536/udp":{},"65535/sctp":{},"80/udp":{},"0001/tcp":{},"7/tcp":{},"99/other":{},"metadata":"ignore"}`, []string{"7/tcp", "80/tcp", "80/udp", "65535/sctp"})
	many := map[string]struct{}{}
	var want []string
	for i := 1; i <= 40; i++ {
		port := strconv.Itoa(i) + "/udp"
		many[port] = struct{}{}
		want = append(want, port)
	}
	body, _ := json.Marshal(many)
	check(string(body), want[:32])
}
