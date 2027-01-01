package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

func TestPullBackupOnly(t *testing.T) {
	p := proxy.Policy{View: proxy.View{Profiles: []proxy.Profile{
		{Name: "first", Endpoint: "http://first.example:8080", Backup: "next", Default: true, Timeout: 10},
		{Name: "next", Endpoint: "socks5h://next.example:1080", Timeout: 10},
	}}}
	var calls []string
	fail := func(ctx context.Context, q engine.Request) (any, error) {
		if _, ok := ctx.Deadline(); !ok || q.Proxy == "" {
			t.Fatal("unexpected direct or unbounded attempt")
		}
		calls = append(calls, q.Proxy)
		return nil, errors.New("private error")
	}
	_, e := pull(t.Context(), fail, p, "docker.io/library/alpine", "", "")
	if e == nil || strings.Contains(e.Error(), "private") || len(calls) != 2 || calls[0] != p.Profiles[0].Endpoint || calls[1] != p.Profiles[1].Endpoint {
		t.Fatal(calls, e)
	}
}

func TestProxyResponseIsRedacted(t *testing.T) {
	t.Chdir(t.TempDir())
	change := proxy.Change{Create: true, Profile: proxy.Profile{Name: "work", Endpoint: "https://example.org:1234", Timeout: 25}, Username: "sample-account", Password: "sample-value"}
	for _, a := range []string{"proxy-save", "proxy-list"} {
		v, e := route(t.Context(), projectRequest{Request: engine.Request{Action: a}, Change: &change})
		b, _ := json.Marshal(v)
		if e != nil || strings.Contains(string(b), "sample-") || !strings.Contains(string(b), `"Authenticated":true`) {
			t.Fatal(a, e)
		}
	}
}

func TestComposePullRespectsProjectPolicy(t *testing.T) {
	const image = "docker.io/library/busybox:1.37.0"
	const endpoint = "socks5h://project.example:1080"
	op := operation{ctx: t.Context(), r: record{Name: "demo"}, policy: proxy.Policy{View: proxy.View{Profiles: []proxy.Profile{
		{Name: "registry", Endpoint: "http://registry.example:8080", Registries: []string{"docker.io"}, Timeout: 15},
		{Name: "project", Endpoint: endpoint, Projects: []string{"demo"}, Timeout: 15},
	}}}}
	id := strings.Repeat("a", 64)
	plan := compose.Plan{Services: []compose.Service{{Image: image, Request: engine.Request{Managed: &engine.Managed{}}}}}
	pulls := 0
	op.run = func(_ context.Context, q engine.Request) (any, error) {
		switch q.Action {
		case "pull":
			if q.Proxy != endpoint || q.Image != image {
				t.Fatal("incorrect project route")
			}
			pulls++
			return id, nil
		case "status":
			if q.Proxy != "" {
				t.Fatal("proxy applied to status")
			}
			return engine.Snapshot{}, nil
		default:
			t.Fatal(q.Action)
			return nil, nil
		}
	}
	next := release{Images: map[string]string{}}
	if err := op.prepare(engine.Snapshot{}, plan, &next, projectRequest{Request: engine.Request{Action: "project-deploy"}, Pull: true}); err != nil || pulls != 1 || next.Images[image] != id {
		t.Fatal(err, pulls)
	}
}
