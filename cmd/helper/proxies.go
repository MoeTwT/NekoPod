package main

import (
	"context"
	"errors"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

var proxies = proxy.Store{Dir: "data/proxy"}

func proxyAPI(ctx context.Context, q projectRequest) (result any, err error) {
	defer func() {
		if q.Action != "proxy-list" {
			engine.Audit(q.Action, "-", err == nil)
		}
	}()
	switch q.Action {
	case "proxy-list":
		p, e := proxies.Read()
		if e != nil {
			return nil, e
		}
		return p.View, nil
	case "proxy-test":
		p, e := proxies.Read()
		if e != nil {
			return nil, e
		}
		return p.Test(ctx, q.Target)
	case "proxy-save":
		if q.Change == nil {
			return nil, engine.ErrInvalid
		}
		return proxies.Update(q.Revision, *q.Change, false)
	case "proxy-delete":
		if q.Target == "" || q.Target != q.Confirm {
			return nil, engine.ErrInvalid
		}
		return proxies.Update(q.Revision, proxy.Change{Profile: proxy.Profile{Name: q.Target}}, true)
	default:
		return nil, engine.ErrInvalid
	}
}

func pull(ctx context.Context, run func(context.Context, engine.Request) (any, error), p proxy.Policy, image, choice, project string) (any, error) {
	attempts, e := p.Route(choice, image, project)
	if e != nil {
		return nil, e
	}
	for i, a := range attempts {
		if i > 0 {
			step(ctx, "切换备用代理")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		attempt := ctx
		var cancel context.CancelFunc
		if a.Timeout > 0 {
			attempt, cancel = context.WithTimeout(ctx, a.Timeout)
		}
		v, e := run(attempt, engine.Request{Action: "pull", Image: image, Proxy: a.Address})
		if cancel != nil {
			cancel()
		}
		if e == nil {
			return v, nil
		}
		if errors.Is(e, engine.ErrRegistryAuth) {
			return nil, engine.ErrRegistryAuth
		}
		switch e.Error() {
		case "manifest unknown", "no image found in manifest list", "no space left on device", "toomanyrequests":
			return nil, e
		}
		if a.Address == "" || errors.Is(e, engine.ErrInvalid) || errors.Is(e, engine.ErrAuthFile) {
			return nil, e
		}
	}
	return nil, errors.New("经代理拉取失败，未回退直连。请检查仓库登录、镜像地址、代理认证或超时")
}
