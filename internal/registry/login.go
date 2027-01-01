package registry

import (
	"context"
	"errors"
	"net/http"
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
func (ca *siteCA) challenge(ctx context.Context, addr string) error {
	client, e := ca.client(addr)
	if e != nil {
		return e
	}
	host := registryHost(ca.Host)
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

func (s *Accounts) Verify(ctx context.Context, policy proxy.Policy, choice, site string, l Login) error {
	if !ValidHost(site) || !l.Valid() {
		return engine.ErrInvalid
	}
	ca, e := s.caFor(site)
	if e != nil {
		return e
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
		e = ca.challenge(attempt, route.Address)
		if e == nil {
			extra, err := engine.ProxyEnv(route.Address)
			if err != nil {
				cancel()
				return err
			}
			_, e = engine.RunRegistry(attempt, extra, []string{"login", "--tls-verify=true", site}, site, l.Username, l.Password, ca.dir)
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
