package registry

import (
	"errors"
	"strings"
)

// PushDestination accepts components, never a transport URL or an implicit tag.
func PushDestination(host, repo, tag string) (string, error) {
	if !ValidHost(host) || !validPath(repo) || !tagName.MatchString(tag) {
		return "", errors.New("请检查仓库地址、镜像路径和标签格式")
	}
	if host == "docker.io" && !strings.Contains(repo, "/") {
		return "", errors.New("推送到 Docker Hub 时请填写命名空间和镜像名")
	}
	dst := host + "/" + repo + ":" + tag
	if len(dst) > 256 || len(host)+1+len(repo) > 255 {
		return "", errors.New("目标镜像地址过长")
	}
	return dst, nil
}
