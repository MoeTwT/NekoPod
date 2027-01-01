package main

import (
	"encoding/json"
	"github.com/MoeTwT/NekoPod/internal/engine"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrantLife(t *testing.T) {
	d := t.TempDir()
	g, key, e := newGrant(d, "test", 1)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(d, g.ID))
	if g.Digest != "" || strings.Contains(string(b), key) || !allowedToken(d, key, g.Expires-1) || allowedToken(d, key, g.Expires) || allowedToken(d, key+"x", 0) {
		t.Fatal("bad grant")
	}
	if _, ok := lookup(d, "../../etc/passwd"); ok {
		t.Fatal("traversal")
	}
	if os.Remove(filepath.Join(d, g.ID)) != nil || allowedToken(d, key, 1) {
		t.Fatal("revocation")
	}
	if _, _, e := newGrant(d, "x", 9999); e == nil {
		t.Fatal("ttl")
	}
}
func TestRedact(t *testing.T) {
	s := engine.Snapshot{Containers: []engine.Container{{Id: "secret", Image: "private", State: "running", Names: []string{"private"}}}}
	b, _ := json.Marshal(redact(s))
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "private") || !strings.Contains(string(b), `"running":1`) {
		t.Fatal("redaction")
	}
}
