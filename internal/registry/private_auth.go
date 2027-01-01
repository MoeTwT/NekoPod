package registry

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

var unsafeRealm = errors.New("仓库要求使用未受信任的认证地址，已停止查询")

// Ask the registry for its challenge without credentials first. An anonymous
// catalog may otherwise return a successful but incomplete list.
func (q PrivateQuery) authorize(ctx context.Context, c *http.Client, l Login, request *http.Request) error {
	ping, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+registryHost(q.Host)+"/v2/", nil)
	if e != nil {
		return badResponse
	}
	res, e := c.Do(ping)
	if e != nil {
		return unavailable
	}
	res.Body.Close()
	if e = checkChallenge(res); e != nil {
		if errors.Is(e, noChallenge) {
			return errors.New("仓库未要求受支持的 HTTPS 认证，已停止查询")
		}
		return e
	}
	for _, h := range res.Header.Values("WWW-Authenticate") {
		scheme, params, _ := strings.Cut(h, " ")
		if strings.EqualFold(scheme, "basic") {
			request.SetBasicAuth(l.Username, l.Password)
			return nil
		}
		if !strings.EqualFold(scheme, "bearer") {
			continue
		}
		endpoint, e := q.tokenEndpoint(params)
		if e != nil {
			return e
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if e != nil {
			return unsafeRealm
		}
		req.SetBasicAuth(l.Username, l.Password)
		req.Header.Set("Accept", "application/json")
		resp, e := c.Do(req)
		if e != nil {
			return unavailable
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return unsafeRealm
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			if q.Repo == "" {
				return catalogDenied
			}
			return privateDenied
		}
		b, e := readResponse(resp.StatusCode, resp.Body)
		if e != nil {
			return e
		}
		var data struct {
			Token       string
			AccessToken string `json:"access_token"`
		}
		if json.Unmarshal(b, &data) != nil {
			return badResponse
		}
		token := data.Token
		if token == "" {
			token = data.AccessToken
		}
		if token == "" || len(token) > 32768 || strings.ContainsAny(token, " \t\r\n") {
			return badResponse
		}
		request.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	return privateDenied
}

// Scope comes exclusively from the validated request. Do not forward the
// registry's suggested scopes, userinfo, query parameters or redirect targets.
func (q PrivateQuery) tokenEndpoint(params string) (string, error) {
	_, attrs, e := mime.ParseMediaType("bearer;" + strings.ReplaceAll(params, ",", ";"))
	if e != nil {
		return "", unsafeRealm
	}
	u, e := url.Parse(attrs["realm"])
	if e != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Fragment != "" || u.RawQuery != "" || u.Opaque != "" {
		return "", unsafeRealm
	}
	if u.Host != registryHost(q.Host) && !(q.Host == "docker.io" && u.Host == "auth.docker.io" && u.Path == "/token") {
		return "", unsafeRealm
	}
	scope := "registry:catalog:*"
	if q.Repo != "" {
		scope = "repository:" + q.Repo + ":pull"
	}
	v := url.Values{"scope": {scope}}
	if service := attrs["service"]; service != "" {
		v.Set("service", service)
	}
	u.RawQuery = v.Encode()
	return u.String(), nil
}
