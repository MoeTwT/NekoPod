package tcpproxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// The package recreates containers.conf during service preparation. Register
// the hook only in that engine's private configuration, before serving the API.
func hookFiles(base string) ([]byte, []byte) {
	path := filepath.Join(base, "helper")
	dir := filepath.Join(base, "data", "tcp-hooks")
	hook, _ := json.Marshal(map[string]any{
		"version": "1.0.0", "hook": map[string]any{"path": path, "args": []string{path, "tcp-hook"}, "timeout": 15},
		"when":   map[string]any{"annotations": map[string]string{"^" + regexp.QuoteMeta(Annotation) + "$": ".+"}},
		"stages": []string{"createRuntime"},
	})
	return hook, []byte("hooks_dir=[" + strconv.Quote(dir) + "]\n")
}
func writePrivate(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".hook-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if err := f.Close(); e != nil {
		return e
	} else if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func Install() error {
	base, e := os.Getwd()
	if e != nil {
		return e
	}
	hook, line := hookFiles(base)
	cfg, e := os.ReadFile("data/containers.conf")
	if e != nil {
		return e
	}
	if !bytes.Contains(cfg, []byte("[engine]\n")) {
		return errors.New("缺少 NekoPod 引擎配置")
	}
	if e = os.MkdirAll("data/tcp-hooks", 0700); e != nil {
		return e
	}
	if e = writePrivate("data/tcp-hooks/tcp.json", hook); e != nil {
		return e
	}
	if bytes.Contains(cfg, line) {
		return nil
	}
	if bytes.Contains(cfg, []byte("hooks_dir")) {
		return errors.New("已有其他 OCI 钩子配置，停止覆盖")
	}
	cfg = bytes.Replace(cfg, []byte("[engine]\n"), append([]byte("[engine]\n"), line...), 1)
	return writePrivate("data/containers.conf", cfg)
}
func Installed() bool {
	base, e := os.Getwd()
	if e != nil {
		return false
	}
	hook, line := hookFiles(base)
	cfg, e := os.ReadFile("data/containers.conf")
	if e != nil || !bytes.Contains(cfg, line) {
		return false
	}
	b, e := os.ReadFile("data/tcp-hooks/tcp.json")
	return e == nil && bytes.Equal(b, hook)
}
