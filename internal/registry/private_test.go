package registry

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/proxy"
)

func TestPrivateBoundary(t *testing.T) {
	const host = "registry.example:5000"
	a := Accounts{Dir: t.TempDir()}
	for _, q := range []PrivateQuery{
		{Host: "https://registry.example"}, {Host: "registry.example/path"}, {Host: host, Tag: "latest"},
		{Host: host, Last: "../a"}, {Host: host, Repo: "/app"}, {Host: host, Repo: "team/../app"},
		{Host: host, Repo: "x?y"}, {Host: host, Repo: "name:latest"}, {Host: host, Repo: "t/%2f"},
		{Host: host, Repo: "app", Last: "a/b"}, {Host: host, Repo: "app", Tag: "a/b"},
		{Host: host, Repo: "app", Tag: "latest", Last: "other"},
	} {
		if q.valid() {
			t.Error("accepted", q)
		}
	}
	for _, name := range []string{"app", "team/app", "group/team/app_v1", "group/team/a--b.c"} {
		q := PrivateQuery{Host: host, Repo: name}
		if !q.valid() {
			t.Error(name)
		}
		if _, e := a.Browse(t.Context(), proxy.Policy{}, "@direct", q); e == nil || !strings.Contains(e.Error(), "尚未登录") {
			t.Fatal("anonymous access", e)
		}
	}
	q := PrivateQuery{Host: "docker.io", Repo: "team/app", Last: "v1"}
	if q.endpoint() != "https://registry-1.docker.io/v2/team/app/tags/list?last=v1&n=25" {
		t.Fatal(q.endpoint())
	}
	for _, realm := range []string{"http://registry-1.docker.io/token", "https://other.example/token", "https://auth.docker.io:443/token", "https://auth.docker.io/other", "https://auth.docker.io/token?foo=bar", "https://user@auth.docker.io/token"} {
		if _, e := q.tokenEndpoint(`realm="` + realm + `"`); !errors.Is(e, unsafeRealm) {
			t.Error("unsafe realm", realm)
		}
	}
	endpoint, e := q.tokenEndpoint(`realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:other:push,pull"`)
	if e != nil || endpoint != "https://auth.docker.io/token?scope=repository%3Ateam%2Fapp%3Apull&service=registry.docker.io" {
		t.Fatal(endpoint, e)
	}
}

func TestPrivatePagination(t *testing.T) {
	q := PrivateQuery{Host: "registry.example"}
	p, e := q.list([]byte(`{"repositories":["team/a","nested/group/b","nested/group/b"]}`), `<https://other.example/?last=fake>; rel="next"`)
	if e != nil || len(p.Repositories) != 2 || p.Next != "nested/group/b" || !p.More {
		t.Fatal(p, e)
	}
	q.Last = p.Next
	if q.endpoint() != "https://registry.example/v2/_catalog?last=nested%2Fgroup%2Fb&n=25" {
		t.Fatal(q.endpoint())
	}
	q.Repo = "team/a"
	q.Last = ""
	var tags []string
	for i := range 27 {
		tags = append(tags, fmt.Sprintf("v%02d", i))
	}
	raw, _ := json.Marshal(map[string]any{"name": q.Repo, "tags": tags})
	p, e = q.list(raw, "")
	if e != nil || p.Next != "v24" || len(p.Tags) != 25 {
		t.Fatal(e)
	}
	q.Last = p.Next
	p, e = q.list(raw, "")
	if e != nil || p.More || len(p.Tags) != 2 || p.Tags[0].Name != "v25" {
		t.Fatal(e)
	}
	p, e = q.list([]byte(`{"name":"team/a","tags":null}`), "")
	if e != nil || p.Tags == nil || len(p.Tags) != 0 {
		t.Fatal(e)
	}
	for _, body := range []string{`{"name":"team/a"}`, `{"name":"other","tags":[]}`, `{"name":"team/a","tags":["x/y"]}`} {
		if _, e = q.list([]byte(body), ""); e != badResponse {
			t.Fatal("bad response accepted")
		}
	}
}

func TestPrivateAuthAndDeniedCatalog(t *testing.T) {
	for _, bearerAuth := range []bool{false, true} {
		l := Login{rand.Text(), rand.Text()}
		ticket := rand.Text()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v2/" {
				if r.Header.Get("Authorization") != "" {
					t.Error("credentials on probe")
				}
				challenge := `Basic realm="test"`
				if bearerAuth {
					challenge = fmt.Sprintf(`Bearer realm="https://%s/token",service="test"`, r.Host)
				}
				w.Header().Set("WWW-Authenticate", challenge)
				w.WriteHeader(401)
				return
			}
			if !bearerAuth || r.URL.Path == "/token" {
				a, b, ok := r.BasicAuth()
				if !ok || a != l.Username || b != l.Password {
					t.Error("missing credentials")
				}
			} else if r.Header.Get("Authorization") != "Bearer "+ticket {
				t.Error("missing token")
			}
			switch r.URL.Path {
			case "/token":
				switch r.URL.Query().Get("scope") {
				case "registry:catalog:*":
					w.WriteHeader(403)
				case "repository:team/app:pull":
					json.NewEncoder(w).Encode(map[string]string{"access_token": ticket})
				default:
					t.Error("unexpected token scope")
				}
			case "/v2/_catalog":
				w.WriteHeader(403)
				fmt.Fprint(w, l.Password)
			case "/v2/team/app/tags/list":
				fmt.Fprint(w, `{"name":"team/app","tags":["latest","rc.1"]}`)
			case "/v2/team/app/manifests/latest":
				fmt.Fprint(w, `{"schemaVersion":2,"layers":[{"size":3},{"size":9}]}`)
			case "/v2/team/app/manifests/redirect":
				http.Redirect(w, r, "/unexpected", 302)
			default:
				t.Error("unexpected endpoint")
				w.WriteHeader(404)
			}
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		c, _ := registryClient("")
		c.Transport = srv.Client().Transport
		q := PrivateQuery{Host: u.Host}
		if _, e := q.browse(t.Context(), c, l); e != catalogDenied {
			t.Fatal("catalog denial")
		}
		q.Repo = "team/app"
		v, e := q.browse(t.Context(), c, l)
		if e != nil || len(v.(PrivatePage).Tags) != 2 {
			t.Fatal(e)
		}
		q.Tag = "latest"
		v, e = q.browse(t.Context(), c, l)
		if e != nil || v.(Tag).Size != 12 {
			t.Fatal(e)
		}
		q.Tag = "redirect"
		if _, e = q.browse(t.Context(), c, l); e == nil {
			t.Fatal("followed redirect")
		}
	}
}

func TestPrivateManifest(t *testing.T) {
	q := PrivateQuery{Repo: "team/app", Tag: "stable"}
	raw := []byte(`{"schemaVersion":2,"manifests":[{"platform":{"os":"linux","architecture":"arm64","variant":"v8"}},{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"windows","architecture":"amd64"}}]}`)
	want := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
	result, e := q.manifest(raw, want)
	if e != nil || result.Digest != want || !slices.Equal(result.Platforms, []string{"arm64/v8", "amd64"}) {
		t.Fatal(result, e)
	}
	if _, e = q.manifest(raw, "sha256:"+strings.Repeat("f", 64)); e != badResponse {
		t.Fatal("digest mismatch")
	}
	for _, body := range []string{`{}`, `{"schemaVersion":2,"layers":[{"size":-1}]}`, `{"schemaVersion":2,"layers":[{"size":9007199254740993}]}`} {
		if _, e = q.manifest([]byte(body), ""); e != badResponse {
			t.Fatal("invalid manifest")
		}
	}
}
