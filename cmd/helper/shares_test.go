package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
)

func TestShareAuthorization(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "volume1", "media")
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.MkdirAll(dir, 0755))
	p := sharePolicy{file: filepath.Join(root, "policy"), root: root, mounts: filepath.Join(root, "mounts"), uid: uint32(os.Getuid())}
	must(os.WriteFile(p.mounts, []byte("1 2 3:4 / /volume1 rw - btrfs none rw\n"), 0600))
	req := []engine.ShareMount{{Source: "/volume1/media", Target: "/data"}}
	deny := func() {
		t.Helper()
		if p.check(req) == nil {
			t.Fatal("unauthorized mount")
		}
	}
	deny()
	grant := func(b string) { t.Helper(); must(os.WriteFile(p.file, []byte(b), 0600)) }
	for _, bad := range []string{`[{"Path":"/volume1/media","Writeable":true}]`, `[{"Path":"/volume1/media"},{"Path":"/volume1/media/a"}]`, `[{"Path":"/volume1/@NekoPod"}]`, "null", "[] {}"} {
		grant(bad)
		if _, e := p.list(); e == nil {
			t.Fatal(bad)
		}
	}
	grant(`[{"Path":"/volume1/media"}]`)
	must(p.check(req))
	list, e := p.list()
	must(e)
	raw, e := json.Marshal(list)
	must(e)
	if !strings.Contains(string(raw), `"Path":"/volume1/media"`) {
		t.Fatal("no choice")
	}
	req[0].Writable = true
	deny()
	grant(`[{"Path":"/volume1/media","Writable":true}]`)
	must(p.check(req))
	req[0].Source += "/child"
	deny()
	req[0].Source = "/volume1/media"
	must(os.Chmod(p.file, 0644))
	deny()
	must(os.Chmod(p.file, 0600))
	must(os.Chmod(filepath.Dir(dir), 0777))
	deny()
	must(os.Chmod(filepath.Dir(dir), 0755))
	must(os.Rename(dir, dir+"2"))
	deny()
	must(os.Symlink(dir+"2", dir))
	deny()
	must(os.Remove(dir))
	must(os.Rename(dir+"2", dir))
	must(os.WriteFile(p.mounts, nil, 0600))
	deny()
}

func TestNoUnauthorizedCreateOrProject(t *testing.T) {
	t.Chdir(t.TempDir())
	q := engine.Request{Action: "create", Target: "demo", Image: strings.Repeat("a", 64), Network: "none", Shares: []engine.ShareMount{{Source: "/volume1/media", Target: "/data"}}}
	if _, e := local(t.Context(), q); e == nil || !strings.Contains(e.Error(), "未授权") {
		t.Fatal(e)
	}
	plan := compose.Plan{Services: []compose.Service{{Name: "web", Request: q}}}
	if e := preflight("owner", engine.Snapshot{}, plan); e == nil || !strings.Contains(e.Error(), "未授权") {
		t.Fatal(e)
	}
}
