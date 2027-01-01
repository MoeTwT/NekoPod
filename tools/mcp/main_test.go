package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransport(t *testing.T) {
	key := "np_" + strings.Repeat("a", 24) + "_" + strings.Repeat("b", 64)
	file := filepath.Join(t.TempDir(), "secret")
	if e := os.WriteFile(file, []byte(key), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("NEKOPOD_TOKEN_FILE", file)
	for _, u := range []string{"http://nas", "https://name:password@nas/", "https://nas/arbitrary", "https://nas/?token=x"} {
		t.Setenv("NEKOPOD_URL", u)
		if _, e := load(); e == nil {
			t.Fatal(u)
		}
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("X-NekoPod-Token") != key || r.URL.RequestURI() != "/webman/3rdparty/NekoPod/api.cgi?view=mcp" {
			t.Error("request")
		}
		w.Write([]byte(`{"podman":"5","private":"secret"}`))
	}))
	defer srv.Close()
	t.Setenv("NEKOPOD_URL", srv.URL)
	t.Setenv("NEKOPOD_CA_FILE", "")
	c, e := load()
	if e != nil {
		t.Fatal(e)
	}
	c.http = srv.Client()
	r, e := c.status(context.Background())
	if e != nil || r["podman"] != "5" || r["private"] != nil {
		t.Fatal(e, r)
	}
	os.Chmod(file, 0644)
	if _, e = load(); e == nil {
		t.Fatal("accepted public token file")
	}
}
