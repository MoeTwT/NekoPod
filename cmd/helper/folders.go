package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

// Use only DSM's root-owned inventory of visible local shares. Never enumerate
// the volume itself or resolve a path supplied by the browser through symlinks.
func (p sharePolicy) roots() (map[string]bool, error) {
	file := filepath.Join(p.root, "etc/samba/smb.share.conf")
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0022 != 0 || st.Sys().(*syscall.Stat_t).Uid != p.uid || st.Size() > 4<<20 {
		return nil, errors.New("无法读取 DSM 共享文件夹清单，仍可使用已授权的目录")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, errPolicy
	}
	defer f.Close()
	roots := map[string]bool{}
	var name, path string
	var visible, writable bool
	flush := func() {
		switch strings.ToLower(name) {
		case "home", "homes", "web", "web_packages", "surveillance", "netbackup", "activebackupforbusiness", "synologydrive", "synologyoffice", "mailplus", "usbshare", "global", "printers", "print$":
			return
		}
		if visible && engine.SharePath(path) && strings.Count(path, "/") == 2 && filepath.Base(path) == name {
			roots[path] = writable
		}
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		s := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(s, "[") {
			flush()
			name, path, visible, writable = "", "", false, false
			if strings.HasSuffix(s, "]") {
				name = s[1 : len(s)-1]
			}
			continue
		}
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "path":
			path = v
		case "browseable", "browsable":
			visible = v == "yes"
		case "writable", "writeable":
			writable = v == "yes"
		case "read only":
			writable = v == "no"
		}
	}
	if scanner.Err() != nil {
		return nil, errPolicy
	}
	flush()
	return roots, nil
}

type folderGrant struct {
	grant
	Device, Inode uint64
}
type folderPage struct {
	Paths                    []string
	CanGrant, CanWrite, More bool
	Problem                  string
}

func (p sharePolicy) folderFile() string {
	return filepath.Join(filepath.Dir(p.file), "project-folders.json")
}
func (p sharePolicy) folders() ([]folderGrant, error) {
	file := p.folderFile()
	info, e := os.Lstat(file)
	if os.IsNotExist(e) {
		return []folderGrant{}, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != p.uid || info.Size() > 512<<10 {
		return nil, errPolicy
	}
	b, e := os.ReadFile(file)
	var list []folderGrant
	if e != nil || json.Unmarshal(b, &list) != nil || len(list) > 64 || list == nil {
		return nil, errPolicy
	}
	for _, g := range list {
		if !engine.SharePath(g.Path) || strings.Count(g.Path, "/") < 3 {
			return nil, errPolicy
		}
	}
	return list, nil
}

func (p sharePolicy) location(path string, roots, volumes map[string]bool) (folderGrant, error) {
	var g folderGrant
	if !engine.SharePath(path) {
		return g, engine.ErrInvalid
	}
	root := "/" + strings.Join(strings.Split(path, "/")[1:3], "/")
	writable, ok := roots[root]
	if !ok {
		return g, errors.New("请选择可浏览的 DSM 共享文件夹")
	}
	for d := path; d != "/"+strings.Split(root, "/")[1]; d = filepath.Dir(d) {
		if volumes[d] {
			return g, errors.New("不能进入其他挂载点")
		}
	}
	if err := p.available(path, volumes); err != nil {
		return g, err
	}
	st, err := os.Lstat(filepath.Join(p.root, path))
	if err != nil || !st.IsDir() {
		return g, engine.ErrInvalid
	}
	stat := st.Sys().(*syscall.Stat_t)
	if st.Mode().Perm()&0022 != 0 || stat.Uid != p.uid && !dsmAdmin(stat.Uid) {
		return g, errors.New("目录须由 root 或 DSM 管理员持有，且组和其他用户不可写")
	}
	return folderGrant{grant{Path: path, Writable: writable, ProjectOwnerUID: stat.Uid}, uint64(stat.Dev), stat.Ino}, nil
}

// An app grant cannot absorb an existing grant by selecting its parent, or
// override a read-only ancestor. The exact root-managed grant always wins.
func (g *folderGrant) constrain(base []grant, saved []folderGrant) error {
	for _, v := range base {
		if g.Path == v.Path || strings.HasPrefix(v.Path, g.Path+"/") {
			return errors.New("请选择具体项目子目录，不能包含已有授权")
		}
		if strings.HasPrefix(g.Path, v.Path+"/") && !v.Writable {
			g.Writable = false
		}
	}
	for _, v := range saved {
		if g.Path != v.Path && engine.Overlap(g.Path, v.Path) {
			return errors.New("该路径与已授权的项目目录重叠")
		}
	}
	return nil
}

func (p sharePolicy) browse(path string, page int, filter string) (folderPage, error) {
	out := folderPage{Paths: []string{}}
	if page < 0 || page > 10000 || len(filter) > 255 {
		return out, engine.ErrInvalid
	}
	roots, e := p.roots()
	if e != nil {
		return out, e
	}
	volumes, e := p.volumes()
	if e != nil {
		return out, e
	}
	if path == "" {
		for r := range roots {
			if _, e := p.location(r, roots, volumes); e == nil {
				out.Paths = append(out.Paths, r)
			}
		}
		slices.Sort(out.Paths)
		return out, nil
	}
	g, e := p.location(path, roots, volumes)
	if e != nil {
		return out, e
	}
	if strings.Count(path, "/") >= 3 {
		base, e := p.read()
		if e != nil {
			return out, e
		}
		saved, e := p.folders()
		if e != nil {
			return out, e
		}
		if err := g.constrain(base, saved); err != nil {
			out.Problem = err.Error()
		} else {
			out.CanGrant = true
			out.CanWrite = g.Writable
		}
	}
	fd, e := syscall.Open(filepath.Join(p.root, path), syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if e != nil {
		return out, errors.New("无法打开文件夹")
	}
	f := os.NewFile(uintptr(fd), filepath.Join(p.root, path))
	defer f.Close()
	const size = 100
	skip := page * size
	for {
		entries, err := f.ReadDir(128)
		for _, d := range entries {
			child := path + "/" + d.Name()
			if !d.IsDir() || !engine.SharePath(child) || volumes[child] || !strings.Contains(strings.ToLower(d.Name()), strings.ToLower(filter)) {
				continue
			}
			if skip > 0 {
				skip--
				continue
			}
			if len(out.Paths) == size {
				out.More = true
				break
			}
			out.Paths = append(out.Paths, child)
		}
		if out.More || err == io.EOF {
			break
		}
		if err != nil {
			return out, errors.New("无法读取子目录")
		}
	}
	slices.Sort(out.Paths)
	return out, nil
}

func (p sharePolicy) inspectFolder(g folderGrant, base []grant, saved []folderGrant) (grant, error) {
	roots, e := p.roots()
	if e != nil {
		return grant{}, e
	}
	volumes, e := p.volumes()
	if e != nil {
		return grant{}, e
	}
	current, e := p.location(g.Path, roots, volumes)
	if e != nil {
		return grant{}, e
	}
	if e = current.constrain(base, saved); e != nil {
		return grant{}, e
	}
	if g.Device != current.Device || g.Inode != current.Inode || g.ProjectOwnerUID != current.ProjectOwnerUID || g.Writable && !current.Writable {
		return grant{}, errors.New("项目目录或权限已改变，请撤销后重新选择")
	}
	return g.grant, nil
}

func (p sharePolicy) projectAccess(path string, write bool) (grant, error) {
	base, e := p.read()
	if e != nil {
		return grant{}, e
	}
	for _, g := range base {
		if g.Path == path {
			return g, p.check([]engine.ShareMount{{Source: path, Writable: write}})
		}
	}
	saved, e := p.folders()
	if e != nil {
		return grant{}, e
	}
	for _, g := range saved {
		if g.Path == path {
			if write && !g.Writable {
				return grant{}, errors.New("项目目录仅授权只读，请使用 :ro 或重新授权")
			}
			return p.inspectFolder(g, base, saved)
		}
	}
	return grant{}, errors.New("项目目录未授权，请点击浏览选择 NAS 文件夹")
}

func (p sharePolicy) projectChoices() ([]choice, error) {
	list, e := p.list()
	if e != nil {
		return nil, e
	}
	base, e := p.read()
	if e != nil {
		return nil, e
	}
	saved, e := p.folders()
	if e != nil {
		return nil, e
	}
	for _, g := range saved {
		c := choice{grant: g.grant, ProjectOnly: true}
		if _, e := p.inspectFolder(g, base, saved); e != nil {
			c.Problem = e.Error()
		} else {
			c.ComposeFiles = p.sources(g.Path)
		}
		list = append(list, c)
	}
	return list, nil
}

func (p sharePolicy) changeFolder(q projectRequest) (any, error) {
	if q.Confirm != q.Target || !engine.SharePath(q.Target) || strings.Count(q.Target, "/") < 3 {
		return nil, engine.ErrInvalid
	}
	saved, e := p.folders()
	if e != nil {
		return nil, e
	}
	i := slices.IndexFunc(saved, func(v folderGrant) bool { return v.Path == q.Target })
	switch q.Action {
	case "folder-revoke":
		if i < 0 {
			return nil, engine.ErrInvalid
		}
		saved = slices.Delete(saved, i, i+1)
	case "folder-grant":
		if i >= 0 || len(saved) >= 64 {
			return nil, errors.New("项目目录已授权或已达上限，请刷新后重试")
		}
		roots, e := p.roots()
		if e != nil {
			return nil, e
		}
		volumes, e := p.volumes()
		if e != nil {
			return nil, e
		}
		g, e := p.location(q.Target, roots, volumes)
		if e != nil {
			return nil, e
		}
		base, e := p.read()
		if e != nil {
			return nil, e
		}
		if e = g.constrain(base, saved); e != nil {
			return nil, e
		}
		if q.Writable && !g.Writable {
			return nil, errors.New("该目录仅可只读授权")
		}
		g.Writable = q.Writable
		saved = append(saved, g)
	default:
		return nil, engine.ErrInvalid
	}
	if e = saveJSON(p.folderFile(), saved); e != nil {
		return nil, e
	}
	return true, nil
}
