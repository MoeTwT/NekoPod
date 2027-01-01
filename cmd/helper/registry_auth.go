package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/registry"
)

var accounts = registry.Accounts{Dir: "data/registry"}

func registryChange(ctx context.Context, q projectRequest) (v registry.View, err error) {
	defer func() { engine.Audit(q.Action, "-", err == nil) }()
	if !registry.ValidHost(q.Registry) {
		return v, errors.New("请输入完整仓库域名或主机名:端口，不要包含协议或路径")
	}
	old, e := accounts.List()
	if e != nil {
		return v, e
	}
	if old.Revision != q.Revision {
		return v, errors.New("仓库登录信息已变化，请刷新后重试")
	}
	exists := slices.Contains(old.Hosts, q.Registry)
	if q.Action == "registry-logout" {
		if !exists || q.Confirm != q.Registry || q.Login != nil {
			return v, engine.ErrInvalid
		}
		return accounts.Update(q.Revision, q.Registry, nil)
	}
	if q.Action != "registry-login" || q.Login == nil || !q.Login.Valid() {
		return v, errors.New("请填写有效的用户名和密码或访问令牌")
	}
	if exists && q.Confirm != q.Registry {
		return v, errors.New("请确认替换该仓库的登录信息")
	}
	policy, e := proxies.Read()
	if e != nil {
		return v, e
	}
	if e = accounts.Verify(ctx, policy, q.Proxy, q.Registry, *q.Login); e != nil {
		return v, e
	}
	return accounts.Update(q.Revision, q.Registry, q.Login)
}

func pullImage(ctx context.Context, q engine.Request, args []string) (string, error) {
	extra, e := engine.ProxyEnv(q.Proxy)
	if e != nil {
		return "", e
	}
	site, _, _ := strings.Cut(q.Image, "/")
	l, e := accounts.ForImage(q.Image)
	if e != nil {
		return "", e
	}
	if l == nil {
		l = &registry.Login{}
	}
	dir, e := accounts.CertDir(site)
	if e != nil {
		return "", e
	}
	return engine.RunRegistry(ctx, extra, args, site, l.Username, l.Password, dir)
}

// Trust changes use the same write lock as login, Podman pulls and Compose.
func registryCA(ctx context.Context, q projectRequest) (v any, err error) {
	switch q.Action {
	case "registry-ca-list":
		return accounts.ListCAs()
	case "registry-ca-preview":
		return registry.PreviewCA(q.Registry, q.CertificatePEM)
	}
	if !registry.ValidHost(q.Registry) {
		return nil, engine.ErrInvalid
	}
	defer func() { engine.Audit(q.Action, "-", err == nil) }()
	switch q.Action {
	case "registry-ca-remove":
		err = accounts.RemoveCA(q.Registry, q.Revision, q.Confirm)
	case "registry-ca-save", "registry-ca-test":
		p, e := proxies.Read()
		if e != nil {
			return nil, e
		}
		if q.Action == "registry-ca-test" {
			return true, accounts.TestCA(ctx, p, q.Proxy, q.Registry, q.Revision)
		}
		err = accounts.SaveCA(ctx, p, q.Proxy, q.Registry, q.CertificatePEM, q.Revision, q.Confirm)
	default:
		return nil, engine.ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	return accounts.ListCAs()
}
