package registry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/proxy"
)

func TestProviderBoundary(t *testing.T) {
	for _, q := range []Query{
		{"custom.invalid", "busybox", 1, false}, {"docker.io", "--foo", 1, false},
		{"docker.io", "x&limit=999", 1, false}, {"docker.io", "a/../b", 1, true},
		{"docker.io", "other.invalid/team/name", 1, true}, {"quay.io", "user/a?x=1", 1, true},
		{"quay.io", "a/%2f", 1, true}, {"quay.io", "team/name:latest", 1, true},
		{"quay.io", "team/name", 0, true}, {"docker.io", "hello", 101, false},
	} {
		_, err := lookup(t.Context(), proxy.Policy{}, "", q, func(context.Context, string, string) ([]byte, error) {
			t.Fatal("invalid input caused network access")
			return nil, nil
		})
		if err == nil {
			t.Fatal(q)
		}
	}
	for q, want := range map[Query]string{
		{"docker.io", "busy box", 2, false}:       "https://hub.docker.com/v2/search/repositories/?page=2&page_size=15&query=busy+box",
		{"docker.io", "library/busybox", 1, true}: "https://hub.docker.com/v2/namespaces/library/repositories/busybox/tags?page=1&page_size=25",
		{"quay.io", "project/repo", 2, true}:      "https://quay.io/api/v1/repository/project/repo/tag/?limit=25&onlyActiveTags=true&page=2",
		{"quay.io", "sample", 1, false}:           "https://quay.io/api/v1/find/repositories?page=1&query=sample",
	} {
		if got, e := q.endpoint(); e != nil || got != want {
			t.Fatal(got, e)
		}
	}
}
func TestProxyRulesAndPagination(t *testing.T) {
	p := proxy.Policy{View: proxy.View{Profiles: []proxy.Profile{
		{Name: "hub", Endpoint: "http://primary.invalid:8888", Registries: []string{"docker.io"}, Timeout: 6, Backup: "second"},
		{Name: "second", Endpoint: "socks5h://backup.invalid:1080", Timeout: 8},
	}}}
	q := Query{"docker.io", "demo", 1, false}
	var attempts []string
	fetchPage := func(ctx context.Context, endpoint, address string) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok || !strings.HasPrefix(endpoint, "https://hub.docker.com/") {
			t.Fatal("unexpected request")
		}
		attempts = append(attempts, address)
		if len(attempts) == 1 {
			return nil, unavailable
		}
		return []byte(`{"next":"https://other.invalid/path","results":[{"repo_name":"demo","is_official":true,"star_count":3,"pull_count":45},{"repo_name":"org/sample","is_official":true},{"repo_name":"bad/../name"},{"repo_name":"org/sample"}]}`), nil
	}
	page, e := lookup(t.Context(), p, "", q, fetchPage)
	if e != nil || !slices.Equal(attempts, []string{p.Profiles[0].Endpoint, p.Profiles[1].Endpoint}) || !page.More || len(page.Repositories) != 2 {
		t.Fatal(page, e)
	}
	r := page.Repositories[0]
	if !r.Official || r.Name != "library/demo" || r.Stars != 3 || r.Pulls != 45 || page.Repositories[1].Official {
		t.Fatal(page)
	}
	b, _ := json.Marshal(page)
	if strings.Contains(string(b), ".invalid") {
		t.Fatal("untrusted pagination link exposed")
	}
	q.Page = maxPage
	page, e = lookup(t.Context(), p, "@direct", q, fetchPage)
	if e != nil || page.More || attempts[2] != "" {
		t.Fatal(e)
	}
	if _, e = lookup(t.Context(), p, "@missing", q, fetchPage); e == nil || len(attempts) != 3 {
		t.Fatal("stale profile fell back")
	}
}
func TestProviderData(t *testing.T) {
	q := Query{Registry: "quay.io", Page: 1}
	page, e := q.decode([]byte(`{"has_additional":true,"results":[{"kind":"repository","name":"demo","namespace":{"name":"org"},"is_public":true,"description":"<b>Example</b> ![badge](https://example.org)"},{"kind":"user","name":"other"},{"kind":"repository","name":"private","namespace":{"name":"org"}}]}`))
	if e != nil || !page.More || len(page.Repositories) != 1 || page.Repositories[0].Name != "org/demo" || page.Repositories[0].Description != "Example" {
		t.Fatal(page, e)
	}
	q.Tags = true
	hash := "sha256:" + strings.Repeat("d", 64)
	page, e = q.decode([]byte(`{"tags":[{"name":"stable","manifest_digest":"` + hash + `"},{"name":"foo/bar"},{"name":"stable"}]}`))
	if e != nil || len(page.Tags) != 1 || page.Tags[0].Digest != hash {
		t.Fatal(page, e)
	}
	q.Registry = "docker.io"
	page, e = q.decode([]byte(`{"results":[{"name":"v1","digest":"not-a-digest","images":[{"architecture":"amd64","os":"linux","size":123},{"architecture":"arm","variant":"v7","os":"linux"},{"architecture":"unknown","os":"unknown"},{"architecture":"386","os":"windows"}]}]}`))
	if e != nil || len(page.Tags) != 1 || page.Tags[0].Digest != "" || page.Tags[0].Size != 123 || !slices.Equal(page.Tags[0].Platforms, []string{"amd64", "arm/v7"}) {
		t.Fatal(page, e)
	}
	for _, invalid := range []string{"{", "null", "{}", "{\"results\":null}"} {
		if _, e = q.decode([]byte(invalid)); e == nil {
			t.Fatal("accepted malformed response")
		}
	}
}
func TestResponseLimitsAndRedirect(t *testing.T) {
	for _, status := range []int{401, 403, 404, 429, 500} {
		_, e := readResponse(status, strings.NewReader("private detail"))
		if e == nil || strings.Contains(e.Error(), "private detail") {
			t.Fatal(e)
		}
	}
	if _, e := readResponse(200, strings.NewReader(strings.Repeat("a", maxBody+1))); !errors.Is(e, badResponse) {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("followed redirect")
		}
		http.Redirect(w, r, "/next", 302)
	}))
	defer server.Close()
	if _, e := fetch(t.Context(), server.URL, ""); !errors.Is(e, unavailable) {
		t.Fatal(e)
	}
}
