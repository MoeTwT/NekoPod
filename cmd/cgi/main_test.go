package main

import "testing"

func TestBrowserRequest(t *testing.T) {
	m := map[string]string{"HTTP_HOST": "nas.test:5001", "REQUEST_METHOD": "POST", "REQUEST_SCHEME": "https", "HTTP_ORIGIN": "https://nas.test:5001", "HTTP_X_NEKOPOD": "1", "CONTENT_TYPE": "application/json"}
	get := func(k string) string { return m[k] }
	if !valid(get) {
		t.Fatal("valid request rejected")
	}
	for k, v := range m {
		m[k] = ""
		if valid(get) {
			t.Errorf("allowed missing %s", k)
		}
		m[k] = v
	}
	m["HTTP_ORIGIN"] = "https://nas.test:5001.evil.test"
	if valid(get) {
		t.Fatal("cross-origin access")
	}
}

func TestTrustedTLSProxy(t *testing.T) {
	rule := proxyRule{Peer: "172.19.0.77", Host: "nas.example.org"}
	m := map[string]string{"REMOTE_ADDR": rule.Peer, "HTTP_HOST": rule.Host, "REQUEST_SCHEME": "http", "HTTP_X_FORWARDED_HOST": rule.Host, "HTTP_X_FORWARDED_PROTO": "https"}
	get := func(k string) string { return m[k] }
	if !rule.matches(get) {
		t.Fatal("trusted route rejected")
	}
	for k, v := range m {
		for _, bad := range []string{"", "http", "172.19.0.78", "wrong.example.org", "https,http", v + ", " + v} {
			if bad == v {
				continue
			}
			m[k] = bad
			if rule.matches(get) {
				t.Fatalf("accepted %s %q", k, bad)
			}
		}
		m[k] = v
	}
	m["HTTP_X_FORWARDED_FOR"] = rule.Peer
	m["REMOTE_ADDR"] = "172.19.0.78"
	if rule.matches(get) {
		t.Fatal("spoofed peer")
	}
	if (proxyRule{}).matches(get) {
		t.Fatal("empty rule")
	}
}
