package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

func TestFolderPicker(t *testing.T) {
	root := t.TempDir()
	p := sharePolicy{file: filepath.Join(root, "shares.json"), root: root, mounts: filepath.Join(root, "mounts"), uid: uint32(os.Getuid())}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	const share = "/volume1/Apps"
	const dir = share + "/Player"
	for _, d := range []string{"etc/samba", dir + "/data", share + "/locked/child", share + "/mount", share + "/.hidden", "/volume1/homes", "/volume1/Hidden"} {
		must(os.MkdirAll(filepath.Join(root, d), 0755))
	}
	cfg := filepath.Join(root, "etc/samba/smb.share.conf")
	must(os.WriteFile(cfg, []byte("[Apps]\n path = /volume1/Apps\n browseable = yes\n writeable = yes\n[homes]\npath=/volume1/homes\nbrowseable=yes\n[Hidden]\npath=/volume1/Hidden\nbrowseable=no\n"), 0644))
	must(os.WriteFile(p.mounts, []byte("1 2 3:4 / /volume1 rw\n1 2 3:4 / /volume1/Apps/mount rw\n"), 0600))
	must(os.WriteFile(p.file, []byte(`[{"Path":"/volume1/Apps/locked"}]`), 0600))
	must(os.Symlink(root, filepath.Join(root, share, "link")))
	const yaml = "services:\n  music:\n    image: example/music\n    volumes: [\"./data:/data\"]\n"
	must(os.WriteFile(filepath.Join(root, dir, "compose.yaml"), []byte(yaml), 0600))
	for _, c := range []struct {
		path, term string
		want       []string
	}{
		{"", "", []string{share}}, {share, "", []string{dir, share + "/locked"}}, {share, "pLaY", []string{dir}},
	} {
		page, e := p.browse(c.path, 0, c.term)
		must(e)
		if !slices.Equal(page.Paths, c.want) {
			t.Fatalf("unexpected listing %v", page)
		}
	}
	change := func(action, path string, write bool) projectRequest {
		return projectRequest{Request: engine.Request{Action: action, Target: path}, Confirm: path, Writable: write}
	}
	for _, path := range []string{share, share + "/link", share + "/../Apps/Player", share + "/mount", share + "/locked", share + "/locked/child", share + "/missing", "/volume1/Hidden/x"} {
		if _, e := p.changeFolder(change("folder-grant", path, true)); e == nil {
			t.Fatalf("unexpected write access %s", path)
		}
	}
	q := change("folder-grant", dir, true)
	if _, e := route(t.Context(), q); !errors.Is(e, engine.ErrInvalid) {
		t.Fatal("grant via ordinary endpoint", e)
	}
	q.Confirm = ""
	if _, e := p.changeFolder(q); e == nil {
		t.Fatal("missing confirmation")
	}
	q.Confirm = dir
	q.Writable = false
	_, e := p.changeFolder(q)
	must(e)
	if _, e := p.projectAccess(dir, true); e == nil {
		t.Fatal("read-only grant became writable")
	}
	_, e = p.changeFolder(change("folder-revoke", dir, false))
	must(e)
	q.Writable = true
	_, e = p.changeFolder(q)
	must(e)
	st, e := os.Stat(p.folderFile())
	must(e)
	if st.Mode().Perm() != 0600 {
		t.Fatal(st.Mode())
	}
	if _, e := p.changeFolder(q); e == nil {
		t.Fatal("duplicate")
	}
	if _, e := p.changeFolder(change("folder-grant", dir+"/data", false)); e == nil {
		t.Fatal("overlap")
	}
	list, e := p.projectChoices()
	must(e)
	if len(list) != 2 || !list[1].ProjectOnly || len(list[1].ComposeFiles) != 1 {
		t.Fatal(list)
	}
	body, e := p.readCompose(dir, "compose.yaml")
	must(e)
	if body != yaml {
		t.Fatal("wrong source")
	}
	req := engine.Request{Shares: []engine.ShareMount{{Source: dir + "/data", Target: "/data", Writable: true}}, Managed: &engine.Managed{ProjectDir: dir, Relative: []int{0}}}
	must(p.checkRequest(req))
	req.Managed.Relative = nil
	if p.checkRequest(req) == nil || p.check([]engine.ShareMount{{Source: dir}}) == nil {
		t.Fatal("absolute path acquired project permission")
	}
	must(os.Rename(filepath.Join(root, dir), filepath.Join(root, dir+"Old")))
	must(os.Mkdir(filepath.Join(root, dir), 0755))
	if _, e := p.projectAccess(dir, false); e == nil {
		t.Fatal("replacement inherited grant")
	}
	_, e = p.changeFolder(change("folder-revoke", dir, false))
	must(e)
	if _, e := p.projectAccess(dir, false); e == nil {
		t.Fatal("revoked grant")
	}
	if _, e := p.changeFolder(change("folder-revoke", share+"/locked", false)); e == nil {
		t.Fatal("removed root-managed grant")
	}
	must(os.Chmod(cfg, 0666))
	if _, e := p.browse("", 0, ""); e == nil {
		t.Fatal("untrusted inventory")
	}
}
