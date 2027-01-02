package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// Pass a single registry entry via an anonymous, sealed file. A regular
// seekable fd is needed because Podman may reopen its authfile multiple times.
func registryFile(host, user, secret string) (*os.File, error) {
	type entry struct {
		Auth string `json:"auth"`
	}
	doc := struct {
		Auths map[string]entry `json:"auths"`
	}{map[string]entry{}}
	if user != "" {
		doc.Auths[host] = entry{base64.StdEncoding.EncodeToString([]byte(user + ":" + secret))}
	}
	fd, e := unix.MemfdCreate("nekopod-registry", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), "registry")
	if e = f.Chmod(0600); e == nil {
		e = json.NewEncoder(f).Encode(doc)
	}
	if e == nil {
		_, e = f.Seek(0, 0)
	}
	if e == nil {
		_, e = unix.FcntlInt(f.Fd(), unix.F_ADD_SEALS, unix.F_SEAL_WRITE|unix.F_SEAL_SHRINK|unix.F_SEAL_GROW|unix.F_SEAL_SEAL)
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}

var ErrRegistryAuth = errors.New("仓库认证失败或没有镜像访问权限，请检查仓库登录和令牌权限")
var ErrAuthFile = errors.New("无法建立仓库认证所需的内存文件")

// RunRegistry is called only with server-validated login or pull arguments.
// Do not return Podman login text or raw authenticated errors to the client.
func RunRegistry(ctx context.Context, extra, args []string, host, user, secret, certDir string) (string, error) {
	if len(args) < 2 || (args[0] != "pull" && args[0] != "login") || (user == "") != (secret == "") {
		return "", ErrInvalid
	}
	if args[0] == "pull" && !strings.HasPrefix(args[len(args)-1], "docker://"+host+"/") {
		return "", ErrInvalid
	}
	if args[0] == "login" && (args[len(args)-1] != host || user == "") {
		return "", ErrInvalid
	}
	f, e := registryFile(host, user, secret)
	if e != nil {
		return "", ErrAuthFile
	}
	defer f.Close()
	argv := []string{args[0], "--authfile=/proc/self/fd/3"}
	if certDir != "" {
		argv = append(argv, "--cert-dir="+certDir)
	}
	argv = append(argv, args[1:]...)
	out, e := run(ctx, extra, []*os.File{f}, argv...)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if args[0] == "login" {
		if e != nil {
			return "", ErrRegistryAuth
		}
		return "", nil
	}
	if e != nil {
		if errors.Is(e, transferTimeout) {
			return "", context.DeadlineExceeded
		}
		msg := strings.ToLower(e.Error())
		if strings.Contains(msg, "unauthorized") || strings.Contains(msg, "denied:") || strings.Contains(msg, "authentication required") {
			return "", ErrRegistryAuth
		}
		if user != "" {
			for _, reason := range []string{"manifest unknown", "no image found in manifest list", "no space left on device", "toomanyrequests"} {
				if strings.Contains(msg, reason) {
					return "", errors.New(reason)
				}
			}
			return "", errors.New("拉取失败，请检查镜像地址、登录权限、证书或网络")
		}
		return "", e
	}
	if !id.MatchString(strings.TrimPrefix(out, "sha256:")) {
		return "", errors.New("无法确认拉取结果，请刷新本地镜像列表")
	}
	return out, nil
}

var ErrPushFailed = errors.New("推送失败，请检查写入权限、标签保护、证书和网络，并核对远端标签")
var ErrPushDigest = errors.New("未取得有效的推送摘要，请先核对远端标签")

func ValidImageID(source string) bool { return id.MatchString(source) }

// PushImage only accepts a local ID and an explicit registry tag. Use a
// separate anonymous fd for the digest so neither output stream is trusted.
func PushImage(ctx context.Context, source, destination, host, user, secret, certDir, proxy string) (string, error) {
	_, path, ok := strings.Cut(destination, "/")
	if !ValidImageID(source) || !ok || !strings.HasPrefix(destination, host+"/") || !image.MatchString(destination) || !strings.Contains(path, ":") || strings.Contains(path, "@") || user == "" || secret == "" {
		return "", ErrInvalid
	}
	extra, e := ProxyEnv(proxy)
	if e != nil {
		return "", e
	}
	f, e := registryFile(host, user, secret)
	if e != nil {
		return "", ErrAuthFile
	}
	defer f.Close()
	fd, e := unix.MemfdCreate("nekopod-digest", unix.MFD_CLOEXEC)
	if e != nil {
		return "", ErrPushDigest
	}
	digest := os.NewFile(uintptr(fd), "digest")
	defer digest.Close()
	args := []string{"push", "--authfile=/proc/self/fd/3", "--digestfile=/proc/self/fd/4", "--quiet", "--tls-verify=true", "--retry=0"}
	if certDir != "" {
		args = append(args, "--cert-dir="+certDir)
	}
	args = append(args, source, "docker://"+destination)
	_, e = run(ctx, extra, []*os.File{f, digest}, args...)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if e != nil {
		return "", ErrPushFailed
	}
	b, e := io.ReadAll(io.NewSectionReader(digest, 0, 72))
	if e != nil || len(b) != 71 || !strings.HasPrefix(string(b), "sha256:") || !id.Match(b[7:]) {
		return "", ErrPushDigest
	}
	return string(b), nil
}
