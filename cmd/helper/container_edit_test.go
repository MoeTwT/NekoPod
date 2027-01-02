package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

func sampleInspect(t *testing.T) containerInspect {
	t.Helper()
	c := containerInspect{ID: strings.Repeat("a", 64), Name: "site", Image: strings.Repeat("b", 64)}
	c.State.Status = "running"
	q := engine.Request{Action: "create", Target: c.Name, Image: c.Image, Network: "none", Env: []string{"A=alpha", "B=beta"}, Command: []string{"serve"}}
	args, e := q.Args()
	if e != nil {
		t.Fatal(e)
	}
	c.Config.CreateCommand = append([]string{"podman"}, args...)
	return c
}

func TestEditRedaction(t *testing.T) {
	raw := sampleInspect(t)
	c, e := raw.source()
	if e != nil {
		t.Fatal(e)
	}
	view := c.view()
	b, _ := json.Marshal(view)
	if strings.Contains(string(b), "alpha") || strings.Contains(string(b), "serve") || !slices.Equal(view.Spec.Env, []string{"A", "B"}) || view.ArgumentCount != 1 {
		t.Fatal("unsafe view")
	}
	q := projectRequest{Revision: view.Revision, Spec: &view.Spec, KeepCommand: true}
	s, e := c.resolve(q)
	if e != nil || len(changes(c.spec, s)) != 0 {
		t.Fatal("failed round trip", e)
	}
	q.Spec.Env = []string{"A", "B=updated", "C="}
	s, e = c.resolve(q)
	if e != nil || s.Env[0] != "A=alpha" || s.Env[1] != "B=updated" || q.Spec.Env[0] != "A" {
		t.Fatal("environment")
	}
	diff := changes(c.spec, s)
	b, _ = json.Marshal(diff)
	if len(diff) != 2 || strings.Contains(string(b), "updated") || strings.Contains(string(b), "beta") {
		t.Fatal("unsafe diff")
	}
	raw.State.StartedAt = "later"
	now, _ := raw.source()
	if _, e = now.resolve(q); !errors.Is(e, staleEdit) {
		t.Fatal("accepted stale revision")
	}
	for _, edit := range []func(*engine.Request){
		func(s *engine.Request) { s.Env = []string{"UNKNOWN"} },
		func(s *engine.Request) { s.Env = []string{"A", "A=again"} },
		func(s *engine.Request) { s.Managed = &engine.Managed{} },
		func(s *engine.Request) { s.Target = "renamed" },
		func(s *engine.Request) { s.Network = "host" },
		func(s *engine.Request) { s.Pod = strings.Repeat("c", 64) },
		func(s *engine.Request) { s.Command = []string{"extra"} },
	} {
		spec := c.view().Spec
		edit(&spec)
		q.Spec = &spec
		if _, e := c.resolve(q); e == nil {
			t.Fatal("accepted invalid edit")
		}
	}
}

func TestEditGuards(t *testing.T) {
	for _, change := range []string{"infra", "paused", "renamed", "compose", "mount", "extra-network", "restart"} {
		raw := sampleInspect(t)
		switch change {
		case "infra":
			raw.IsInfra = true
		case "paused":
			raw.State.Status = "paused"
		case "renamed":
			raw.Name = "previous"
		case "compose":
			raw.Config.Labels = map[string]string{"io.nekopod.project-id": "project"}
		case "mount":
			json.Unmarshal([]byte(`[{"Type":"volume","Name":"anonymous"}]`), &raw.Mounts)
		case "extra-network":
			raw.NetworkSettings.Networks = map[string]json.RawMessage{"other": nil}
		case "restart":
			raw.HostConfig.RestartPolicy.Name = "always"
		}
		if _, e := raw.source(); e == nil {
			t.Fatal("unsafe source", change)
		}
	}
	c, _ := sampleInspect(t).source()
	snap := engine.Snapshot{}
	if c.preflight(snap, c.spec) == nil {
		t.Fatal("missing image")
	}
	snap.Images = []engine.Image{{Id: c.spec.Image}}
	if e := c.preflight(snap, c.spec); e != nil {
		t.Fatal(e)
	}
	c.spec.Volume = "missing"
	if c.preflight(snap, c.spec) == nil {
		t.Fatal("missing volume")
	}
}

func TestRebuildRecovery(t *testing.T) {
	for _, failure := range []string{"create", "start", "restore", "stopped", "keep", "cleanup"} {
		t.Run(failure, func(t *testing.T) {
			c, _ := sampleInspect(t).source()
			if failure == "stopped" || failure == "keep" || failure == "cleanup" {
				c.State = "exited"
			}
			id := strings.Repeat("c", 64)
			var calls []string
			run := func(_ context.Context, a ...string) (string, error) {
				calls = append(calls, a[0])
				switch a[0] {
				case "create":
					if failure == "create" {
						return "", errors.New("private detail")
					}
					return id, nil
				case "start":
					if a[1] == id || failure == "restore" {
						return "", errors.New("private detail")
					}
				case "rm":
					if slices.Contains(a, "-v") {
						t.Fatal("removed volume")
					}
					if failure == "cleanup" {
						return "", errors.New("busy")
					}
					if c.State == "running" && a[2] != id {
						t.Fatal("wrong cleanup target")
					}
				case "container":
					return "running", nil
				}
				return "", nil
			}
			result, e := c.rebuild(t.Context(), c.spec, failure == "keep", run)
			if c.State == "running" {
				if e == nil || strings.Contains(e.Error(), "private detail") || strings.Contains(e.Error(), "未能完整恢复") != (failure == "restore") {
					t.Fatal(e)
				}
				expected := "stop rename create start rm rename start container"
				if failure == "create" {
					expected = "stop rename create rename start container"
				}
				if failure == "restore" {
					expected = "stop rename create start rm rename start"
				}
				if strings.Join(calls, " ") != expected {
					t.Fatal(calls)
				}
			} else if e != nil || result.ID != id || (result.Backup != "") != (failure != "stopped") || (result.Warning != "") != (failure == "cleanup") || slices.Contains(calls, "start") || slices.Contains(calls, "stop") || slices.Contains(calls, "rm") == (failure == "keep") {
				t.Fatal(result, e, calls)
			}
		})
	}
}

func TestEditRuntimeProxy(t *testing.T) {
	raw := sampleInspect(t)
	p := engine.RuntimeProxy{Endpoint: "https://proxy.example:8443", NoProxy: "db,localhost"}
	req := engine.Request{Action: "create", Target: raw.Name, Image: raw.Image, Network: "nekopod", RuntimeProxy: p, Env: []string{"A=alpha"}}
	args, err := req.Args()
	if err != nil {
		t.Fatal(err)
	}
	raw.Config.CreateCommand = append([]string{"podman"}, args...)
	source, err := raw.source()
	if err != nil {
		t.Fatal(err)
	}
	view := source.view()
	if view.Spec.RuntimeProxy != p || !slices.Equal(view.Spec.Env, []string{"A"}) {
		t.Fatal("proxy variables leaked into editor")
	}
	view.Spec.RuntimeProxy = engine.RuntimeProxy{}
	view.Spec.Env = append(view.Spec.Env, "ALL_PROXY=manual")
	updated, err := source.resolve(projectRequest{Revision: view.Revision, Spec: &view.Spec, KeepCommand: true})
	if err != nil {
		t.Fatal(err)
	}
	diff := changes(source.spec, updated)
	if !slices.Equal(diff, []editChange{{"运行时代理", p.Endpoint, ""}, {"代理绕过列表", p.NoProxy, ""}, {"环境变量 ALL_PROXY", "", "新增"}}) {
		t.Fatal(diff)
	}
}

func TestDetailsFields(t *testing.T) {
	c := sampleInspect(t)
	if err := json.Unmarshal([]byte(`{"Mounts":[{"Type":"bind","Source":"/etc","Destination":"/etc"},{"Type":"volume","Name":"cache","Source":"/private","Destination":"/cache"},{"Type":"bind","Source":"/volume1/Media","Destination":"/music"}]}`), &c); err != nil {
		t.Fatal(err)
	}
	v := c.details()
	raw, e := json.Marshal(v)
	if e != nil || len(v.Mounts) != 2 || v.Mounts[0].Source != "cache" || v.Mounts[1].Source != "/volume1/Media" || strings.Contains(string(raw), "alpha") || strings.Contains(string(raw), "/private") {
		t.Fatal(v, e)
	}
}
