package main

import (
	"net"
	"testing"
)

func TestDirectLAN(t *testing.T) {
	const host = "10.23.45.6:5000"
	env := map[string]string{"HTTP_HOST": host, "HTTP_ORIGIN": "http://" + host, "SERVER_ADDR": "10.23.45.6", "SERVER_PORT": "5000", "REMOTE_ADDR": "10.23.45.7", "REQUEST_SCHEME": "http"}
	get := func(k string) string { return env[k] }
	addresses := func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("10.23.45.6"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	if !directLAN(get, addresses) {
		t.Fatal("direct client")
	}
	for k, v := range map[string]string{
		"HTTP_HOST": "nas.test:5000", "HTTP_ORIGIN": "http://" + host + ".invalid", "SERVER_ADDR": "10.23.45.8", "SERVER_PORT": "8080", "REQUEST_SCHEME": "https", "HTTPS": "on", "HTTP_FORWARDED": "for=test", "HTTP_VIA": "example", "HTTP_X_FORWARDED_PROTO": "http", "HTTP_X_FORWARDED_HOST": host, "HTTP_X_FORWARDED_PORT": "5000", "HTTP_X_FORWARDED_FOR": "10.23.45.7", "HTTP_X_REAL_IP": "10.23.45.7",
	} {
		old := env[k]
		env[k] = v
		if directLAN(get, addresses) {
			t.Fatal(k)
		}
		env[k] = old
	}
	for _, query := range []string{"view=mcp", "view=grants", "view=folders"} {
		env["QUERY_STRING"] = query
		if directLAN(get, addresses) {
			t.Fatal(query)
		}
	}
	delete(env, "QUERY_STRING")
	for _, peer := range []string{"", "127.0.0.1", "10.23.45.6", "10.23.46.7", "203.0.113.1"} {
		env["REMOTE_ADDR"] = peer
		if directLAN(get, addresses) {
			t.Fatal(peer)
		}
	}
	env["REMOTE_ADDR"] = "10.23.45.7"
	if directLAN(get, func() ([]net.Addr, error) { return nil, net.ErrClosed }) {
		t.Fatal("unavailable interfaces")
	}
}

func TestPublicAccess(t *testing.T) {
	env := map[string]string{"REQUEST_METHOD": "POST", "HTTP_X_NEKOPOD": "1", "CONTENT_TYPE": "application/json", "REMOTE_ADDR": "203.0.113.7", "SERVER_ADDR": "203.0.113.8", "SERVER_PORT": "5001"}
	get := func(k string) string { return env[k] }
	for _, tc := range []struct {
		scheme, host string
		allow        bool
	}{
		{"https", "dsm.example.org", true}, {"https", "dsm.example.org:5001", true}, {"http", "dsm.example.org:5000", false},
		{"http", "203.0.113.8:5000", false}, {"https", "203.0.113.8:5001", false}, {"https", "[2001:db8::8]:5001", false},
		{"https", "[::ffff:203.0.113.8]", false}, {"https", "127.0.0.1", false}, {"https", "10.0.0.2:5001", false}, {"https", "203.0.113.8.", false},
		{"https", "203.0.113.0x8", false}, {"https", "2147483647", false}, {"https", "nas.example.org@203.0.113.8", false}, {"https", "dsm.example.org/path", false},
	} {
		env["HTTP_HOST"] = tc.host
		env["REQUEST_SCHEME"] = tc.scheme
		env["HTTP_ORIGIN"] = tc.scheme + "://" + tc.host
		if valid(get) != tc.allow || secure(get) != tc.allow {
			t.Fatal(tc)
		}
	}
}
