// Package registry handles public catalog queries and private registry logins.
// Public search uses fixed HTTPS endpoints and never receives login data.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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

type Query struct {
	Registry, Term string
	Page           int
	Tags           bool
}
type Repository struct {
	Name, Description string
	Official          bool
	Stars, Pulls      int64
}
type Tag struct {
	Name, Digest string
	Platforms    []string
	Size         int64
}
type Page struct {
	Repositories []Repository
	Tags         []Tag
	More         bool
}

const maxPage = 100
const maxBody = 2 << 20

var (
	markup      = regexp.MustCompile(`<[^>]*>|!?\[[^\]\n]*\]\([^\n)]*\)`)
	keyword     = regexp.MustCompile(`^[a-z0-9][a-z0-9._ -]{0,79}$`)
	repository  = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	tagName     = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	digest      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	arch        = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)
	badResponse = errors.New("仓库返回的数据格式异常，请稍后重试或直接输入完整镜像地址")
	unavailable = errors.New("无法连接镜像仓库，请检查网络、代理和证书")
)

func (q Query) endpoint() (string, error) {
	if q.Page < 1 || q.Page > maxPage {
		return "", engine.ErrInvalid
	}
	if q.Tags {
		if !validRepo(q.Term) {
			return "", errors.New("仓库名应为 命名空间/镜像名")
		}
	} else if !keyword.MatchString(q.Term) {
		return "", errors.New("请用英文、数字、点、空格、下划线或短横线搜索，最多 80 个字符")
	}
	params := url.Values{"page": {strconv.Itoa(q.Page)}}
	if !q.Tags {
		params.Set("query", q.Term)
	}
	var base string
	switch q.Registry {
	case "docker.io":
		base = "https://hub.docker.com/v2/search/repositories/"
		params.Set("page_size", "15")
		if q.Tags {
			ns, repo, _ := strings.Cut(q.Term, "/")
			base = "https://hub.docker.com/v2/namespaces/" + ns + "/repositories/" + repo + "/tags"
			params.Set("page_size", "25")
		}
	case "quay.io":
		base = "https://quay.io/api/v1/find/repositories"
		if q.Tags {
			base = "https://quay.io/api/v1/repository/" + q.Term + "/tag/"
			params.Set("limit", "25")
			params.Set("onlyActiveTags", "true")
		}
	default:
		return "", engine.ErrInvalid
	}
	return base + "?" + params.Encode(), nil
}

func validRepo(name string) bool { return len(name) <= 200 && repository.MatchString(name) }

func Lookup(ctx context.Context, p proxy.Policy, choice string, q Query) (Page, error) {
	return lookup(ctx, p, choice, q, fetch)
}

func lookup(ctx context.Context, p proxy.Policy, choice string, q Query, get func(context.Context, string, string) ([]byte, error)) (Page, error) {
	endpoint, e := q.endpoint()
	if e != nil {
		return Page{}, e
	}
	attempts, e := p.Route(choice, q.Registry+"/catalog", "")
	if e != nil {
		return Page{}, e
	}
	for _, a := range attempts {
		if ctx.Err() != nil {
			return Page{}, unavailable
		}
		timeout := a.Timeout
		if timeout <= 0 {
			timeout = 20 * time.Second
		}
		attempt, cancel := context.WithTimeout(ctx, timeout)
		data, err := get(attempt, endpoint, a.Address)
		cancel()
		if err == nil {
			return q.decode(data)
		}
		if !errors.Is(err, unavailable) {
			return Page{}, err
		}
	}
	return Page{}, unavailable
}

func registryClient(address string) (*http.Client, error) {
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 65536}
	if address != "" {
		u, e := url.Parse(address)
		if e != nil {
			return nil, engine.ErrInvalid
		}
		tr.Proxy = http.ProxyURL(u)
	}

	return &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

func fetch(ctx context.Context, endpoint, address string) ([]byte, error) {
	client, e := registryClient(address)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return nil, engine.ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "NekoPod")
	res, e := client.Do(req)
	if e != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	return readResponse(res.StatusCode, res.Body)
}

func readResponse(status int, body io.Reader) ([]byte, error) {
	switch status {
	case http.StatusOK:
	case 401, 403, 404:
		return nil, errors.New("仓库不存在或不允许匿名访问，请检查镜像名及访问权限")
	case 429:
		return nil, errors.New("仓库请求次数已达上限，请稍后重试")
	default:
		return nil, unavailable
	}
	data, e := io.ReadAll(io.LimitReader(body, maxBody+1))
	if e != nil {
		return nil, unavailable
	}
	if len(data) > maxBody {
		return nil, badResponse
	}
	return data, nil
}

// Ignore upstream links, credentials, HTML and all fields unrelated to the UI.
type entry struct {
	Repo                            string `json:"repo_name"`
	Short                           string `json:"short_description"`
	Official                        bool   `json:"is_official"`
	Stars                           int64  `json:"star_count"`
	Pulls                           int64  `json:"pull_count"`
	Name, Description, Kind, Digest string
	Namespace                       struct{ Name string }
	Public                          bool   `json:"is_public"`
	Manifest                        string `json:"manifest_digest"`
	Size                            int64
	Images                          []struct {
		Architecture, OS, Variant string
		Size                      int64
	}
}

func (q Query) decode(data []byte) (Page, error) {
	var r struct {
		Results, Tags []entry
		Next          string
		Additional    bool `json:"has_additional"`
	}
	if json.Unmarshal(data, &r) != nil {
		return Page{}, badResponse
	}
	rows := r.Results
	more := r.Next != ""
	if q.Registry == "quay.io" {
		more = r.Additional
		if q.Tags {
			rows = r.Tags
		}
	}
	if rows == nil || len(rows) > 100 {
		return Page{}, badResponse
	}
	out := Page{Repositories: []Repository{}, Tags: []Tag{}, More: more && q.Page < maxPage}
	seen := map[string]bool{}
	for _, v := range rows {
		if q.Tags {
			if !tagName.MatchString(v.Name) || seen[v.Name] {
				continue
			}
			seen[v.Name] = true
			t := Tag{Name: v.Name, Digest: v.Digest, Platforms: []string{}}
			if q.Registry == "quay.io" {
				t.Digest = v.Manifest
				t.Size = v.Size
			}
			if !digest.MatchString(t.Digest) {
				t.Digest = ""
			}
			for _, image := range v.Images {
				if image.OS != "linux" || image.Architecture == "unknown" || !arch.MatchString(image.Architecture) {
					continue
				}
				name := image.Architecture
				if name == "amd64" {
					t.Size = image.Size
				}
				if arch.MatchString(image.Variant) {
					name += "/" + image.Variant
				}
				if len(t.Platforms) < 24 && !slices.Contains(t.Platforms, name) {
					t.Platforms = append(t.Platforms, name)
				}
			}
			out.Tags = append(out.Tags, t)
			continue
		}
		name, desc := v.Repo, v.Short
		official := false
		if q.Registry == "quay.io" {
			if v.Kind != "repository" || !v.Public {
				continue
			}
			name, desc = v.Namespace.Name+"/"+v.Name, v.Description
		} else if v.Official {
			if !strings.Contains(name, "/") {
				name = "library/" + name
			}
			official = strings.HasPrefix(name, "library/")
		}
		if !validRepo(name) || seen[name] {
			continue
		}
		seen[name] = true
		if q.Registry == "quay.io" {
			// Quay frequently supplies a Markdown README rather than a summary.
			desc = markup.ReplaceAllString(desc, " ")
			desc = strings.TrimLeft(desc, "# *[]\n\t")
		}
		text := []rune(strings.Join(strings.Fields(desc), " "))
		if len(text) > 180 {
			text = append(text[:180], '…')
		}
		out.Repositories = append(out.Repositories, Repository{name, string(text), official, v.Stars, v.Pulls})
	}
	return out, nil
}
