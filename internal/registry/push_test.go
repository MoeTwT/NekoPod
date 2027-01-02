package registry

import (
	"strings"
	"testing"
)

func TestPushDestination(t *testing.T) {
	const host = "registry.example:5443"
	if dst, e := PushDestination(host, "team/sub/app-v1", "Release_1.2"); e != nil || dst != "registry.example:5443/team/sub/app-v1:Release_1.2" {
		t.Fatal(dst, e)
	}
	for _, tc := range [][3]string{
		{"docker.io", "busybox", "v1"}, {"registry.example:0", "team/app", "v1"}, {"https://example.org", "repo", "v1"},
		{host, "/etc/passwd", "tag"}, {host, "docker://external.example/app", "v1"}, {host, "team/app:stable", "tag"}, {host, "repo@sha256:abc", "tag"}, {host, "a/../b", "v1"}, {host, "A/b", "ok"},
		{host, "team/name", ""}, {host, "team/name", "-bad"}, {host, "app", "x/y"}, {host, "team/name", strings.Repeat("a", 129)}, {host, strings.Repeat("a", 240), "latest"},
	} {
		if _, e := PushDestination(tc[0], tc[1], tc[2]); e == nil {
			t.Fatal(tc)
		}
	}
}
