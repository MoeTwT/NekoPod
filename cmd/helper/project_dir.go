package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
)

// Only relative binds marked by the server-side planner may refer to a
// descendant of the selected grant. Absolute mounts still need an exact grant.
func (p sharePolicy) checkRequest(q engine.Request) error {
	m := q.Managed
	if m == nil || m.ProjectDir == "" {
		return p.check(q.Shares)
	}
	dir := m.ProjectDir
	if !engine.SharePath(dir) {
		return engine.ErrInvalid
	}
	required := []engine.ShareMount{{Source: dir}}
	var children []string
	for i, mount := range q.Shares {
		if slices.Contains(m.Relative, i) {
			if mount.Source != dir {
				if !strings.HasPrefix(mount.Source, dir+"/") || !engine.SharePath(mount.Source) {
					return engine.ErrInvalid
				}
				children = append(children, mount.Source)
			}
			required[0].Writable = required[0].Writable || mount.Writable
		} else {
			required = append(required, mount)
		}
	}
	if e := p.check(required); e != nil {
		return e
	}
	if len(children) == 0 {
		return nil
	}
	volumes, e := p.volumes()
	if e != nil {
		return e
	}
	grants, e := p.read()
	if e != nil {
		return e
	}
	idx := slices.IndexFunc(grants, func(g grant) bool { return g.Path == dir })
	if idx < 0 || required[0].Writable && !grants[idx].Writable {
		return errPolicy
	}
	for _, child := range children {
		if e = p.checkPath(child, volumes, grants[idx]); e != nil {
			return fmt.Errorf("请检查项目子目录 %s：%w", child, e)
		}
		for path := child; path != dir; path = filepath.Dir(path) {
			if volumes[path] {
				return errors.New("项目子目录不能跨越其他挂载点")
			}
		}
	}
	return nil
}

// Export only the saved revision. Never overwrite files on a share.
// Create with O_EXCL and roll back this attempt if any file cannot be written.
func (p sharePolicy) exportDraft(f compose.Files) (err error) {
	if e := f.CheckSize(); e != nil {
		return e
	}
	if f.Directory == "" || strings.TrimSpace(f.YAML) == "" {
		return engine.ErrInvalid
	}
	if e := p.check([]engine.ShareMount{{Source: f.Directory, Writable: true}}); e != nil {
		return e
	}
	dir := filepath.Join(p.root, f.Directory)
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Sys().(*syscall.Stat_t).Uid != p.uid || st.Mode().Perm()&0022 != 0 {
		return errors.New("保存配置需要 root 持有且组和其他用户不可写的项目目录")
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return errors.New("无法打开项目目录")
	}
	defer root.Close()
	files := []struct{ name, body string }{{"compose.yaml", f.YAML}, {"compose.override.yaml", f.Override}, {".env", f.EnvFile}}
	for _, file := range files {
		if _, e := root.Lstat(file.name); !os.IsNotExist(e) {
			return fmt.Errorf("项目目录中已有 %s 或无法访问，未写入文件", file.name)
		}
	}
	var created []string
	defer func() {
		if err != nil {
			for _, name := range created {
				root.Remove(name)
			}
		}
	}()
	for _, file := range files {
		if file.body == "" {
			continue
		}
		out, e := root.OpenFile(file.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return fmt.Errorf("无法新建 %s", file.name)
		}
		created = append(created, file.name)
		_, e = out.WriteString(file.body)
		if e == nil {
			e = out.Sync()
		}
		if closeErr := out.Close(); e != nil || closeErr != nil {
			return fmt.Errorf("保存 %s 失败", file.name)
		}
	}
	return nil
}

// Read only an explicitly chosen, single-link regular Compose file. Never
// follow symlinks, load .env implicitly, or interpret a user-supplied path.
var composeSources = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}

func (p sharePolicy) readCompose(dir, name string) (string, error) {
	if !slices.Contains(composeSources, name) || !engine.SharePath(dir) {
		return "", engine.ErrInvalid
	}
	if e := p.check([]engine.ShareMount{{Source: dir}}); e != nil {
		return "", e
	}
	volumes, e := p.volumes()
	if e != nil || volumes[filepath.Join(dir, name)] {
		return "", errors.New("无法确认配置文件的挂载点")
	}
	invalid := errors.New("请选择项目目录内的普通 Compose 文件，不支持链接、空文件及超过 128 KiB 的文件")
	d, e := syscall.Open(filepath.Join(p.root, dir), syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if e != nil {
		return "", invalid
	}
	defer syscall.Close(d)
	fd, e := syscall.Openat(d, name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC|syscall.O_NOCTTY, 0)
	if e != nil {
		return "", invalid
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Sys().(*syscall.Stat_t).Nlink != 1 || st.Size() <= 0 || st.Size() > 128<<10 {
		return "", invalid
	}
	b, e := io.ReadAll(io.LimitReader(f, (128<<10)+1))
	if e != nil || len(b) > 128<<10 || len(b) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", invalid
	}
	return string(b), nil
}
