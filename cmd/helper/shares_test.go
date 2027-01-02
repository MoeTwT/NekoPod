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

func TestProjectDirectory(t *testing.T) {
	root := t.TempDir()
	p := sharePolicy{root: root, file: filepath.Join(root, "policy"), mounts: filepath.Join(root, "mounts"), uid: uint32(os.Getuid())}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	const dir = "/volume1/Apps/Player"
	const mounts = "1 2 3:4 / /volume1 rw - btrfs none rw\n"
	local := filepath.Join(root, dir)
	must(os.MkdirAll(local+"/data", 0755))
	must(os.WriteFile(p.mounts, []byte(mounts), 0600))
	grant := func(write bool) {
		data, _ := json.Marshal([]grant{{Path: dir, Writable: write}})
		must(os.WriteFile(p.file, data, 0600))
	}
	f := compose.Files{YAML: "services: {app: {image: busybox, volumes: ['./data:/data']}}", Directory: dir, EnvFile: "FEATURE=1"}
	plan, e := compose.Compile(t.Context(), "demo", token(), f)
	must(e)
	q := plan.Services[0].Request
	grant(false)
	if p.checkRequest(q) == nil || p.exportDraft(f) == nil {
		t.Fatal("allowed writes to read-only directory")
	}
	q.Shares[0].Writable = false
	must(p.checkRequest(q))
	grant(true)
	q.Shares[0].Writable = true
	must(p.checkRequest(q))
	if p.check(q.Shares) == nil {
		t.Fatal("allowed absolute child")
	}
	must(os.WriteFile(p.mounts, []byte(mounts+"2 3 4:5 / "+dir+"/data rw - btrfs none rw\n"), 0600))
	if p.checkRequest(q) == nil {
		t.Fatal("crossed mount")
	}
	must(os.WriteFile(p.mounts, []byte(mounts), 0600))
	must(os.Rename(local+"/data", local+"/old"))
	if p.checkRequest(q) == nil {
		t.Fatal("accepted missing directory")
	}
	must(os.Symlink(local+"/old", local+"/data"))
	if p.checkRequest(q) == nil {
		t.Fatal("accepted symlink")
	}
	must(os.Symlink(p.file, local+"/.env"))
	if p.exportDraft(f) == nil {
		t.Fatal("followed symlink")
	}
	if _, e = os.Lstat(local + "/compose.yaml"); !os.IsNotExist(e) {
		t.Fatal("partial export")
	}
	must(os.Remove(local + "/.env"))
	must(p.exportDraft(f))
	for file, expect := range map[string]string{"compose.yaml": f.YAML, ".env": f.EnvFile} {
		path := filepath.Join(local, file)
		content, e := os.ReadFile(path)
		must(e)
		info, e := os.Stat(path)
		must(e)
		if string(content) != expect || info.Mode().Perm() != 0600 {
			t.Fatal(file)
		}
	}
	f.YAML = "changed"
	if p.exportDraft(f) == nil {
		t.Fatal("overwrote configuration")
	}
	raw, e := os.ReadFile(local + "/compose.yaml")
	must(e)
	if string(raw) == f.YAML {
		t.Fatal("overwritten")
	}
}
