package engine

import (
	"crypto/rand"
	"slices"
	"strings"
	"testing"
)

func TestRuntimeProxyValidation(t *testing.T) {
	for _, addr := range []string{"http://proxy.example:8080", "https://nas:443", "socks5://[fd00::1]:1080", "socks5h://host.containers.internal:7890"} {
		p := RuntimeProxy{Endpoint: addr, NoProxy: "localhost,::1,127.0.0.1,db,.example.org,api:8080,10.0.0.0/8,[fd00::2]:80"}
		if e := p.Validate(); e != nil {
			t.Fatal(addr, e)
		}
	}
	secret := rand.Text()
	for _, addr := range []string{"file:///etc/hosts", "ftp://proxy:21", "http://localhost:7890", "http://127.0.0.9:80", "http://[::1]:8080", "http://[::ffff:127.0.0.1]:80", "http://0.0.0.0:80", "https://[::]:443", "http://proxy", "http://proxy:0", "http://proxy:65536", "http://proxy:80/", "http://proxy:80?a", "https://proxy:80#", "http://" + secret + "@proxy:80", "http://" + secret + "%40proxy:80", "http://proxy:80\n--privileged", "http://127.1:80", "http://2130706433:80", "http://0x7f000001:80", "http://0X7F.1:80", "http://[::ffff:224.0.0.1]:80"} {
		if e := (RuntimeProxy{Endpoint: addr}).Validate(); e == nil || strings.Contains(e.Error(), secret) {
			t.Fatal("invalid endpoint accepted or disclosed")
		}
	}
	for _, bypass := range []string{"*", "not valid", "a,,b", "https://proxy", "host:0", "foo:80000", "localhost,\n--env", "10.0.0.1/48", strings.Repeat("a,", 64) + "b"} {
		if e := (RuntimeProxy{Endpoint: "http://nas:8080", NoProxy: bypass}).Validate(); e == nil {
			t.Fatal(bypass)
		}
	}
}
func TestRuntimeProxyRoundTrip(t *testing.T) {
	q := Request{Action: "create", Target: "test", Image: strings.Repeat("a", 64), Network: "nekopod", Env: []string{"FEATURE=1"}, Command: []string{"--env", "NO_PROXY=manual"}}
	args, e := q.Args()
	if e != nil || slices.Contains(args, runtimeProxyLabel) || !slices.Contains(args, "--http-proxy=false") {
		t.Fatal(args, e)
	}
	q.RuntimeProxy = RuntimeProxy{Endpoint: "socks5h://proxy.example:1080", NoProxy: "db,.example.org"}
	for _, pod := range []bool{false, true} {
		if pod {
			q.Network = ""
			q.Pod = strings.Repeat("b", 64)
		}
		args, e = q.Args()
		if e != nil {
			t.Fatal(e)
		}
		for _, k := range runtimeKeys {
			want := q.RuntimeProxy.Endpoint
			if strings.EqualFold(k, "NO_PROXY") {
				want = q.RuntimeProxy.NoProxy
			}
			if !slices.Contains(args, k+"="+want) {
				t.Fatal(k)
			}
		}
		for _, a := range [][]string{args, append([]string{"create"}, args[2:]...)} {
			decoded, e := DecodeCreate(append([]string{"podman"}, a...))
			if e != nil || decoded.RuntimeProxy != q.RuntimeProxy || !slices.Equal(decoded.Env, q.Env) || !slices.Equal(decoded.Command, q.Command) {
				t.Fatal(decoded, e)
			}
		}
		args[slices.Index(args, "https_proxy="+q.RuntimeProxy.Endpoint)] = "https_proxy=http://other:80"
		if _, e := DecodeCreate(append([]string{"podman"}, args...)); e == nil {
			t.Fatal("accepted altered environment")
		}
	}
	q.Network = "none"
	q.Pod = ""
	if _, e := q.Args(); e == nil {
		t.Fatal("network=none")
	}
	q.Network = "nekopod"
	for _, key := range []string{"http_proxy", "HTTPS_PROXY", "No_Proxy", "ALL_PROXY"} {
		q.Env = []string{key + "=manual"}
		if _, e := q.Args(); e == nil {
			t.Fatal(key)
		}
	}
	q.RuntimeProxy = RuntimeProxy{}
	if _, e := q.Args(); e != nil {
		t.Fatal("manual proxy rejected", e)
	}
}

func TestTransparentRoundTrip(t *testing.T) {
	q := Request{Action: "create", Target: "player", Image: strings.Repeat("a", 64), Network: "nekopod", RuntimeProxy: RuntimeProxy{Transparent: true, Endpoint: "http://192.0.2.1:3128", NoProxy: "198.51.100.0/24"}}
	args, err := q.Args()
	if err != nil || !slices.Contains(args, "--annotation") || slices.Contains(args, "--env") {
		t.Fatal(args, err)
	}
	decoded, err := DecodeCreate(append([]string{"podman"}, args...))
	if err != nil || decoded.RuntimeProxy != q.RuntimeProxy {
		t.Fatal(decoded, err)
	}
	for _, v := range []string{"pod", "none", "manual"} {
		next := q
		switch v {
		case "pod":
			next.Network = ""
			next.Pod = strings.Repeat("b", 64)
		case "none":
			next.Network = "none"
		case "manual":
			next.Env = []string{"HTTPS_PROXY=manual"}
		}
		if _, err := next.Args(); err == nil {
			t.Fatal(v)
		}
	}
}
