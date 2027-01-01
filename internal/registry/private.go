package registry

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

// The client never supplies a URL, a token scope or an upstream pagination link.
type PrivateQuery struct{ Host, Repo, Last, Tag string }
type PrivatePage struct {
	Page
	Next string
}

const pageSize = 25
const manifestTypes = "application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json"

var privateRepo = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$`)
var catalogDenied = errors.New("仓库未开放镜像目录或没有列举权限，请输入镜像路径直接查询标签")
var privateDenied = errors.New("仓库登录已失效或没有读取权限，请检查令牌权限或更新登录")
var missing = errors.New("未找到镜像或标签，请核对镜像路径和读取权限")

func registryHost(site string) string {
	if site == "docker.io" {
		return "registry-1.docker.io"
	}
	return site
}
func validPath(s string) bool { return len(s) <= 255 && privateRepo.MatchString(s) }
func (q PrivateQuery) valid() bool {
	if !ValidHost(q.Host) {
		return false
	}
	if q.Repo == "" {
		return q.Tag == "" && (q.Last == "" || validPath(q.Last))
	}
	if !validPath(q.Repo) || len(q.Host)+1+len(q.Repo) > 256 {
		return false
	}
	if q.Tag != "" {
		return q.Last == "" && tagName.MatchString(q.Tag)
	}
	return q.Last == "" || tagName.MatchString(q.Last)
}
func (q PrivateQuery) endpoint() string {
	base := "https://" + registryHost(q.Host) + "/v2/"
	if q.Tag != "" {
		return base + q.Repo + "/manifests/" + q.Tag
	}
	path := "_catalog"
	if q.Repo != "" {
		path = q.Repo + "/tags/list"
	}
	params := url.Values{"n": {strconv.Itoa(pageSize)}}
	if q.Last != "" {
		params.Set("last", q.Last)
	}
	return base + path + "?" + params.Encode()
}
func (s *Accounts) Browse(ctx context.Context, p proxy.Policy, choice string, q PrivateQuery) (any, error) {
	if !q.valid() {
		return nil, errors.New("请输入镜像路径，如 team/app，不要包含协议、标签或摘要")
	}
	login, e := s.forHost(q.Host)
	if e != nil {
		return nil, e
	}
	if login == nil {
		return nil, errors.New("此仓库尚未登录，请先登录仓库")
	}
	ca, e := s.caFor(q.Host)
	if e != nil {
		return nil, e
	}
	attempts, e := p.Route(choice, q.Host+"/catalog", "")
	if e != nil {
		return nil, e
	}
	for _, a := range attempts {
		if ctx.Err() != nil {
			break
		}
		client, err := ca.client(a.Address)
		if err != nil {
			return nil, err
		}
		timeout := a.Timeout
		if timeout <= 0 {
			timeout = 20 * time.Second
		}
		attempt, cancel := context.WithTimeout(ctx, timeout)
		v, err := q.browse(attempt, client, *login)
		cancel()
		if !errors.Is(err, unavailable) {
			return v, err
		}
	}
	return nil, unavailable
}

func (q PrivateQuery) browse(ctx context.Context, c *http.Client, l Login) (any, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, q.endpoint(), nil)
	if e != nil {
		return nil, engine.ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	if q.Tag != "" {
		req.Header.Set("Accept", manifestTypes)
	}
	if e = q.authorize(ctx, c, l, req); e != nil {
		return nil, e
	}
	res, e := c.Do(req)
	if e != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403, 404, 405, 501:
		if q.Repo == "" {
			return nil, catalogDenied
		}
		if res.StatusCode == 401 || res.StatusCode == 403 {
			return nil, privateDenied
		}
		return nil, missing
	case 301, 302, 303, 307, 308:
		return nil, errors.New("仓库返回重定向，已停止查询，请核对仓库地址")
	}
	raw, e := readResponse(res.StatusCode, res.Body)
	if e != nil {
		return nil, e
	}
	if q.Tag != "" {
		return q.manifest(raw, res.Header.Get("Docker-Content-Digest"))
	}
	return q.list(raw, res.Header.Get("Link"))
}

// Use only the last validated name as a cursor, never follow Link URLs.
// Some registries ignore n and return the entire tag list on every request.
func (q PrivateQuery) list(raw []byte, link string) (PrivatePage, error) {
	var data struct {
		Name         string
		Repositories []string
		Tags         json.RawMessage
	}
	if json.Unmarshal(raw, &data) != nil {
		return PrivatePage{}, badResponse
	}
	names := data.Repositories
	if q.Repo != "" {
		if data.Name != q.Repo || len(data.Tags) == 0 || json.Unmarshal(data.Tags, &names) != nil {
			return PrivatePage{}, badResponse
		}
	} else if names == nil {
		return PrivatePage{}, badResponse
	}
	if len(names) > 10000 {
		return PrivatePage{}, badResponse
	}
	if q.Last != "" {
		if i := slices.Index(names, q.Last); i >= 0 {
			names = names[i+1:]
		}
	}
	out := PrivatePage{Page: Page{Repositories: []Repository{}, Tags: []Tag{}}}
	link = strings.ToLower(link)
	more := len(names) > pageSize || strings.Contains(link, `rel="next"`) || strings.Contains(link, "rel=next")
	names = names[:min(len(names), pageSize)]
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if q.Repo == "" {
			if !validPath(name) {
				return PrivatePage{}, badResponse
			}
			out.Repositories = append(out.Repositories, Repository{Name: name})
		} else {
			if !tagName.MatchString(name) {
				return PrivatePage{}, badResponse
			}
			out.Tags = append(out.Tags, Tag{Name: name, Platforms: []string{}})
		}
	}
	if more && len(names) > 0 {
		out.Next = names[len(names)-1]
		out.More = true
	}
	return out, nil
}

// Fetch manifests only on demand. No layer or config blob is downloaded.
func (q PrivateQuery) manifest(raw []byte, header string) (Tag, error) {
	var doc struct {
		SchemaVersion int
		Manifests     []struct {
			Platform struct{ Architecture, Variant, OS string }
		}
		Layers []struct{ Size int64 }
	}
	sum := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
	if (header != "" && header != sum) || json.Unmarshal(raw, &doc) != nil || doc.SchemaVersion != 2 || (doc.Manifests == nil && doc.Layers == nil) {
		return Tag{}, badResponse
	}
	t := Tag{Name: q.Tag, Digest: sum, Platforms: []string{}}
	for _, m := range doc.Manifests {
		p := m.Platform
		if p.OS != "linux" || p.Architecture == "unknown" || !arch.MatchString(p.Architecture) {
			continue
		}
		name := p.Architecture
		if arch.MatchString(p.Variant) {
			name += "/" + p.Variant
		}
		if len(t.Platforms) < 24 && !slices.Contains(t.Platforms, name) {
			t.Platforms = append(t.Platforms, name)
		}
	}
	for _, l := range doc.Layers {
		if l.Size < 0 || l.Size > 1<<53-t.Size {
			return Tag{}, badResponse
		}
		t.Size += l.Size
	}
	return t, nil
}
