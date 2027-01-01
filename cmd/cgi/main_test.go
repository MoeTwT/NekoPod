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
