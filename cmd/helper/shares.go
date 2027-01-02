package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type grant struct {
	Path            string
	Writable        bool
	ProjectOwnerUID uint32 `json:",omitempty"`
}
type sharePolicy struct {
	file, root, mounts string
	uid                uint32
}

// The service working directory and data are private to root. There is no
// HTTP write API for shares.json, and the policy cannot set a host path prefix.
var shares = sharePolicy{file: "data/shares.json", root: "/", mounts: "/proc/self/mountinfo"}
var errPolicy = errors.New("共享目录授权文件无效，请检查 data/shares.json 的内容、所有者和权限")

func (p sharePolicy) read() ([]grant, error) {
	info, e := os.Lstat(p.file)
	if os.IsNotExist(e) {
		return []grant{}, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != p.uid || info.Size() > 64<<10 {
		return nil, errPolicy
	}
	f, e := os.Open(p.file)
	if e != nil {
		return nil, errPolicy
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	var grants []grant
	if d.Decode(&grants) != nil || d.Decode(new(any)) != io.EOF || grants == nil || len(grants) > 64 {
		return nil, errPolicy
	}
	for i, g := range grants {
		if !engine.SharePath(g.Path) {
			return nil, errPolicy
		}
		for _, other := range grants[:i] {
			if engine.Overlap(g.Path, other.Path) {
				return nil, errPolicy
			}
		}
	}
	return grants, nil
}

func (p sharePolicy) volumes() (map[string]bool, error) {
	f, e := os.Open(p.mounts)
	if e != nil {
		return nil, errors.New("无法确认存储卷挂载状态")
	}
	defer f.Close()
	volumes := map[string]bool{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) > 4 {
			volumes[strings.ReplaceAll(fields[4], `\040`, " ")] = true
		}
	}
	if scanner.Err() != nil {
		return nil, errors.New("无法读取存储卷挂载状态")
	}
	return volumes, nil
}

// Podman persists source paths and may reopen them after a restart. A
// non-administrator must not be able to replace any component by renaming it.
func (p sharePolicy) available(path string, volumes map[string]bool) error {
	return p.checkPath(path, volumes, grant{})
}

// Only the root-authorized project itself may have a pinned DSM administrator
// owner. The parent share and all intermediate subdirectories stay root-only.
func trustedProjectOwner(dir string, uid uint32, g grant, admin func(uint32) bool) bool {
	return g.Path == dir && g.ProjectOwnerUID != 0 && uid == g.ProjectOwnerUID && admin(uid)
}

func dsmAdmin(uid uint32) bool {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return false
	}
	group, err := user.LookupGroup("administrators")
	if err != nil || group.Gid != "101" {
		return false
	}
	ids, err := u.GroupIds()
	return err == nil && slices.Contains(ids, group.Gid)
}

func (p sharePolicy) checkPath(path string, volumes map[string]bool, project grant) error {
	parts := strings.Split(path[1:], "/")
	if !volumes["/"+parts[0]] {
		return errors.New("存储卷未挂载")
	}
	dir := p.root
	for i, part := range parts {
		dir = filepath.Join(dir, part)
		st, e := os.Lstat(dir)
		if e != nil || !st.IsDir() {
			return errors.New("目录不存在、不可访问或经过符号链接")
		}
		if i < len(parts)-1 {
			uid := st.Sys().(*syscall.Stat_t).Uid
			if st.Mode().Perm()&0022 != 0 || (uid != p.uid && !trustedProjectOwner(dir, uid, project, dsmAdmin)) {
				return errors.New("上级目录须由 root 持有且组和其他用户不可写。项目目录可由本机管理员单独授权指定的 DSM 管理员所有者")
			}
		}
	}
	return nil
}

type choice struct {
	ProjectOnly  bool     `json:",omitempty"`
	ComposeFiles []string `json:",omitempty"`
	grant
	Problem string
}

func (p sharePolicy) list() ([]choice, error) {
	grants, e := p.read()
	if e != nil {
		return nil, e
	}
	list := []choice{}
	if len(grants) == 0 {
		return list, nil
	}
	volumes, e := p.volumes()
	if e != nil {
		return nil, e
	}
	for _, g := range grants {
		c := choice{grant: g}
		if e := p.available(g.Path, volumes); e != nil {
			c.Problem = e.Error()
		} else {
			c.ComposeFiles = p.sources(g.Path)
		}
		list = append(list, c)
	}
	return list, nil
}

func (p sharePolicy) check(req []engine.ShareMount) error {
	if len(req) == 0 {
		return nil
	}
	grants, e := p.read()
	if e != nil {
		return e
	}
	volumes, e := p.volumes()
	if e != nil {
		return e
	}
	for _, s := range req {
		found := false
		for _, g := range grants {
			if g.Path != s.Source {
				continue
			}
			found = true
			if s.Writable && !g.Writable {
				return fmt.Errorf("%s 仅授权只读，请指定 :ro 或 read_only: true", g.Path)
			}
			if e := p.available(g.Path, volumes); e != nil {
				return fmt.Errorf("%s：%w", g.Path, e)
			}
			break
		}
		if !found {
			return errors.New("该共享目录未授权，请使用本机管理员授权的完整路径")
		}
	}
	return nil
}

func (p sharePolicy) sources(dir string) []string {
	var names []string
	for _, name := range composeSources {
		st, err := os.Lstat(filepath.Join(p.root, dir, name))
		if err == nil && st.Mode().IsRegular() && st.Sys().(*syscall.Stat_t).Nlink == 1 && st.Size() > 0 && st.Size() <= 128<<10 {
			names = append(names, name)
		}
	}
	return names
}
