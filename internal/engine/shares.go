package engine

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ShareMount is a request, never proof of permission. The helper checks the
// administrator's allowlist independently just before calling Podman.
type ShareMount struct {
	Source, Target string
	Writable       bool
}

var sharePath = regexp.MustCompile(`^/volume[1-9][0-9]{0,3}(/[\p{L}\p{N}_-][\p{L}\p{N}_. -]*){1,12}$`)

func SharePath(s string) bool {
	if len(s) > 1024 || !sharePath.MatchString(s) {
		return false
	}
	for _, part := range strings.Split(s, "/")[2:] {
		if len(part) > 255 || strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return false
		}
	}
	return true
}

func Overlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (q Request) shareArgs(args []string) ([]string, error) {
	if len(q.Shares) == 0 {
		return args, nil
	}
	if len(q.Shares) > 8 {
		return nil, errors.New("每个容器最多挂载 8 个共享目录")
	}
	var targets []string
	if q.Mount != "" {
		targets = append(targets, q.Mount)
	}
	if q.Managed != nil {
		for _, v := range q.Managed.Mounts {
			targets = append(targets, v.Path)
		}
	}
	for _, s := range q.Shares {
		if !SharePath(s.Source) || !mount.MatchString(s.Target) || len(s.Target) > 512 {
			return nil, errors.New("共享目录需为已授权的 /volume数字/目录，容器路径请使用 /data、/mnt、/config 等受支持的路径")
		}
		for _, dst := range targets {
			if Overlap(s.Target, dst) {
				return nil, fmt.Errorf("容器挂载路径重复或嵌套：%s 与 %s", dst, s.Target)
			}
		}
		targets = append(targets, s.Target)
		mode := "ro"
		if s.Writable {
			mode = "rw"
		}
		args = append(args, "--mount", "type=bind,src="+s.Source+",dst="+s.Target+",bind-nonrecursive,bind-propagation=private,nodev,nosuid,"+mode)
	}
	return args, nil
}
