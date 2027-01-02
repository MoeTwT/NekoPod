package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type Attempt struct {
	Address string
	Timeout time.Duration
}

func (p Policy) address(v Profile) string {
	if a, ok := p.Accounts[v.Name]; ok {
		u, e := url.Parse(v.Endpoint)
		if e != nil {
			return ""
		}
		u.User = url.UserPassword(a.Username, a.Password)
		return u.String()
	}
	return v.Endpoint
}

func (p Policy) selectProfile(registry, project string) int {
	selected := -1
	for i, v := range p.Profiles {
		if v.Default {
			selected = i
		}
	}
	for i, v := range p.Profiles {
		if slices.Contains(v.Registries, registry) {
			selected = i
			break
		}
	}
	if project != "" {
		for i, v := range p.Profiles {
			if slices.Contains(v.Projects, project) {
				selected = i
				break
			}
		}
	}
	if selected >= 0 && slices.Contains(p.Profiles[selected].Bypass, registry) {
		return -1
	}
	return selected
}

func (p Policy) Route(choice, image, project string) ([]Attempt, error) {
	registry, _, _ := strings.Cut(image, "/")
	direct := []Attempt{{}}
	if choice == "@direct" {
		return direct, nil
	}
	var attempts []Attempt
	if choice != "" && !strings.HasPrefix(choice, "@") {
		if _, e := engine.ProxyEnv(choice); e != nil {
			return nil, e
		}
		attempts = []Attempt{{Address: choice}}
	} else {
		i := p.selectProfile(registry, project)
		if choice != "" {
			i = p.index(strings.TrimPrefix(choice, "@"))
			if i < 0 {
				return nil, errors.New("所选代理不存在，请重新选择")
			}
		}
		if i < 0 {
			return direct, nil
		}
		v := p.Profiles[i]
		for _, name := range []string{v.Name, v.Backup} {
			if name == "" {
				continue
			}
			k := p.index(name)
			if k < 0 {
				return nil, errUnreadable
			}
			profile := p.Profiles[k]
			attempts = append(attempts, Attempt{p.address(profile), time.Duration(profile.Timeout) * time.Second})
		}
	}
	// Go's environment proxy transport silently bypasses loopback destinations.
	// Require an explicit direct route instead of ignoring the user's selection.
	u, e := url.Parse("https://" + registry)
	if e != nil {
		return nil, engine.ErrInvalid
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	if u.Hostname() == "localhost" || ip.IsLoopback() {
		return nil, errors.New("回环仓库请明确选择直连")
	}
	return attempts, nil
}

func (p Policy) Test(ctx context.Context, name string) (string, error) {
	i := p.index(name)
	if i < 0 {
		return "", engine.ErrInvalid
	}
	v := p.Profiles[i]
	u, e := url.Parse(p.address(v))
	if e != nil {
		return "", engine.ErrInvalid
	}
	tr := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	cl := http.Client{Transport: tr, Timeout: time.Duration(v.Timeout) * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://registry-1.docker.io/v2/", nil)
	if e != nil {
		return "", engine.ErrInvalid
	}
	start := time.Now()
	r, e := cl.Do(req)
	if e != nil {
		return "", errors.New("连接失败，请检查代理地址、认证、证书或超时")
	}
	r.Body.Close()
	if r.StatusCode != 200 && r.StatusCode != 401 {
		return "", fmt.Errorf("仓库响应异常（HTTP %d）", r.StatusCode)
	}
	return fmt.Sprintf("Docker Hub 可达 · %d ms", time.Since(start).Milliseconds()), nil
}
