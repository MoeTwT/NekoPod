package engine

import (
	"slices"
	"strings"
	"testing"
)

func TestSubnets(t *testing.T) {
	for _, tc := range []struct{ routes, want string }{
		{"default via 192.168.20.1\n172.17.0.0/16 dev docker0", "10.207.81.0/24"},
		{"10.207.81.1 dev tun0", "10.208.81.0/24"},
		{"10.0.0.0/8 dev vpn", ""}, {"", ""}, {"bogus", ""},
	} {
		got, err := PickSubnet(strings.NewReader(tc.routes))
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Fatalf("%q: %q %v", tc.routes, got, err)
		}
	}
}
func TestDenyUnsafe(t *testing.T) {
	image := strings.Repeat("a", 64)
	for _, q := range []Request{
		{Action: "exec", Target: image}, {Action: "rm", Target: "--all"}, {Action: "rm", Target: "abcdef"},
		{Action: "create", Target: "ok", Image: image, Network: "host"},
		{Action: "create", Target: "ok", Image: image, Network: "container:other"},
		{Action: "create", Target: "ok", Image: image, Network: "nekopod", Volume: "/etc", Mount: "/data"},
		{Action: "create", Target: "ok", Image: image, Network: "nekopod", Volume: "np", Mount: "/data/../etc"},
		{Action: "create", Target: "ok", Image: image, Network: "nekopod", Env: []string{"PATH"}},
		{Action: "create", Target: "ok", Image: image, Network: "nekopod", HostPort: 80, Port: 80},
		{Action: "pull", Image: "oci:/etc:tag"}, {Action: "pull", Image: "test/image"}, {Action: "pull", Image: "a.b/test", Proxy: "file:///tmp"},
		{Action: "volume-rm", Target: "-a"}, {Action: "network-rm", Target: "nekopod"},
	} {
		if _, e := q.Args(); e == nil {
			t.Errorf("accepted %+v", q)
		}
	}
}
func TestCreate(t *testing.T) {
	q := Request{Action: "create", Target: "test", Image: strings.Repeat("a", 64), Network: "nekopod", HostPort: 8888, Port: 80, Loopback: true, Command: []string{"--privileged", "test;echo"}, Env: []string{"DATA=a b"}}
	a, e := q.Args()
	if e != nil || !slices.Contains(a, "127.0.0.1:8888:80/tcp") || !slices.Contains(a, "--http-proxy=false") || !slices.Contains(a, "DATA=a b") || a[len(a)-3] != q.Image || !slices.Equal(a[len(a)-2:], q.Command) {
		t.Fatal(a, e)
	}
}
func TestProxies(t *testing.T) {
	for _, p := range []string{"socks5h", "socks5", "https", "http"} {
		if a, e := ProxyEnv(p + "://127.0.0.1:7890"); e != nil || len(a) != 2 {
			t.Fatal(p, a, e)
		}
	}
	for _, p := range []string{"http://", "socks4://host:1234", "ftp://x:1", "http://example.org:443/path", "http://example.org:0", "http://example.org:65536"} {
		if _, e := ProxyEnv(p); e == nil {
			t.Fatal(p)
		}
	}
}
func TestLimit(t *testing.T) {
	b := limitBuffer{Max: 3}
	for _, s := range []string{"ab", "cdef", "g"} {
		n, e := b.Write([]byte(s))
		if e != nil || n != len(s) {
			t.Fatal(n, e)
		}
	}
	if b.String() != "abc" {
		t.Fatal(b.String())
	}
}

func TestPodCompatibility(t *testing.T) {
	key := strings.Repeat("b", 64)
	q := Request{Action: "pod-create", Target: "stack", Network: "nekopod", Port: 80, HostPort: 8181, Loopback: true}
	a, e := q.Args()
	if e != nil || !slices.Contains(a, "--share-parent=false") || !slices.Contains(a, "--infra=true") || !slices.Contains(a, "127.0.0.1:8181:80/tcp") || !slices.Contains(a, podLabel+"=1") {
		t.Fatal(a, e)
	}
	member := Request{Action: "create", Target: "app", Image: strings.Repeat("a", 64), Pod: key, Memory: 64, CPUShares: 512}
	a, e = member.Args()
	if e != nil || !slices.Contains(a, "--pod") || !slices.Contains(a, key) || slices.Contains(a, "--network") || !slices.Contains(a, "--memory=64m") || !slices.Contains(a, "--cpu-shares=512") {
		t.Fatal(a, e)
	}
	for _, bad := range []Request{
		{Action: "pod-create", Target: "stack", Network: "host"},
		{Action: "pod-create", Target: "stack", Network: "none", Port: 80, HostPort: 8181},
		{Action: "pod-rm", Target: "--all"},
		{Action: "create", Target: "app", Image: member.Image, Pod: "new:bad"},
		{Action: "create", Target: "app", Image: member.Image, Pod: key, Network: "nekopod"},
		{Action: "create", Target: "app", Image: member.Image, Pod: key, Port: 80, HostPort: 8181},
	} {
		if _, e = bad.Args(); e == nil {
			t.Fatal(bad)
		}
	}
	raw := `[{"Id":"POD","InfraId":"INFRA","Labels":{"io.nekopod.managed":"1","private":"hidden"},"Containers":[{"Id":"INFRA"},{"Id":"member"}]}]`
	pods, e := parsePods(strings.NewReplacer("POD", key, "INFRA", member.Image).Replace(raw))
	if e != nil || len(pods) != 1 || !pods[0].Managed || pods[0].Members != 1 {
		t.Fatal(pods, e)
	}
	if checkPod(pods, key, "pod-rm") == nil || checkPod(pods, key, "create") != nil {
		t.Fatal("member guard")
	}
	pods[0].Members = 0
	if checkPod(pods, key, "pod-rm") != nil {
		t.Fatal("empty pod")
	}
	pods[0].Managed = false
	if checkPod(pods, key, "create") == nil {
		t.Fatal("unmanaged pod")
	}
}

func TestEnhancedLimits(t *testing.T) {
	q := Request{Action: "create", Mode: "enhanced", Image: strings.Repeat("1", 64), Target: "web", Network: "nekopod", CPUMilli: 500, PidsLimit: 64}
	a, e := q.Args()
	if e != nil || !slices.Contains(a, "--cpus=0.500") || !slices.Contains(a, "--pids-limit=64") {
		t.Fatal(a, e)
	}
	for _, bad := range []struct {
		mode      string
		cpu, pids int
	}{{"native", 500, 64}, {"", 1, 0}, {"enhanced", -1, 64}, {"enhanced", 2001, 1}, {"enhanced", 0, -1}, {"enhanced", 500, 65537}} {
		q.Mode, q.CPUMilli, q.PidsLimit = bad.mode, bad.cpu, bad.pids
		if _, e = q.Args(); e == nil {
			t.Fatal(bad)
		}
	}
}
