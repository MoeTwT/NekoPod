package registry

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

var bearer = regexp.MustCompile(`(?i)^bearer\s+(?:[^,]+,\s*)*?realm\s*=\s*"https://[^"]+"`)
var noChallenge = errors.New("仓库未要求受支持的 HTTPS 认证，未保存凭据")

// A public /v2/ returning 200 can make podman login appear successful even
// when the registry has never checked the supplied credentials.
func challenge(ctx context.Context, site, addr string) error {
	host := site
	if host == "docker.io" {
		host = "registry-1.docker.io"
	}
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 65536}
	if addr != "" {
		u, e := url.Parse(addr)
		if e != nil {
			return engine.ErrInvalid
		}
		tr.Proxy = http.ProxyURL(u)
	}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/v2/", nil)
	if e != nil {
		return engine.ErrInvalid
	}
	res, e := client.Do(req)
	if e != nil {
		return unavailable
	}
	defer res.Body.Close()
	return checkChallenge(res)
}

func checkChallenge(res *http.Response) error {
	if res.StatusCode >= 500 || res.StatusCode == 407 {
		return unavailable
	}
	if res.StatusCode != http.StatusUnauthorized {
		return noChallenge
	}
	for _, h := range res.Header.Values("WWW-Authenticate") {
		if strings.HasPrefix(strings.ToLower(h), "basic ") || bearer.MatchString(h) {
			return nil
		}
	}
	return noChallenge
}

func Verify(ctx context.Context, policy proxy.Policy, choice, site string, l Login) error {
	if !ValidHost(site) || !l.Valid() {
		return engine.ErrInvalid
	}
	routes, e := policy.Route(choice, site+"/login", "")
	if e != nil {
		return e
	}
	for _, route := range routes {
		if ctx.Err() != nil {
			break
		}
		timeout := route.Timeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		attempt, cancel := context.WithTimeout(ctx, timeout)
		e = challenge(attempt, site, route.Address)
		if e == nil {
			extra, err := engine.ProxyEnv(route.Address)
			if err != nil {
				cancel()
				return err
			}
			_, e = engine.RunRegistry(attempt, extra, []string{"login", "--tls-verify=true", site}, site, l.Username, l.Password)
		}
		cancel()
		if e == nil {
			return nil
		}
		if !errors.Is(e, unavailable) && !errors.Is(e, context.DeadlineExceeded) {
			return e
		}
	}
	return unavailable
}
