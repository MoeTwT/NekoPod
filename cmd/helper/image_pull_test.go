package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

func TestTransferOwnershipAndCancel(t *testing.T) {
	var tracker transferTracker
	var l lane
	started := make(chan engine.Request, 1)
	run := func(ctx context.Context, q engine.Request) (any, error) {
		started <- q
		<-ctx.Done()
		return nil, ctx.Err()
	}
	const image = "docker.io/library/sample:stable"
	p := proxy.Policy{View: proxy.View{Profiles: []proxy.Profile{{Name: "local", Endpoint: "http://example.invalid:8080", Timeout: 8, Registries: []string{"docker.io"}}}}}
	job, e := tracker.start(&l, p, image, "", run)
	if e != nil {
		t.Fatal(e)
	}
	defer tracker.shutdown()
	req := <-started
	if req.Action != "pull" || req.Image != image || req.Proxy != p.Profiles[0].Endpoint {
		t.Fatal(req)
	}
	if _, e = tracker.start(&l, p, image, "", run); e == nil {
		t.Fatal("overlapping transfers")
	}
	if _, e = tracker.cancelJob("stale"); e == nil {
		t.Fatal("stale cancellation")
	}
	if got := tracker.status(); got.Done || got.ID != job.ID {
		t.Fatal(got)
	}
	if _, e = tracker.cancelJob(job.ID); e != nil {
		t.Fatal(e)
	}
	<-tracker.done
	state := tracker.status()
	if !state.Done || !state.Canceled || state.Error != "" {
		t.Fatal(state)
	}
	if !l.write.TryLock() {
		t.Fatal("writer still locked")
	}
	l.write.Unlock()
}
func TestTransferChecksAndErrors(t *testing.T) {
	var tracker transferTracker
	var l lane
	run := func(ctx context.Context, q engine.Request) (any, error) {
		return nil, errors.New("upstream private detail")
	}
	for _, image := range []string{"-a", "bad name", "dir:/tmp/file", "https://example.invalid/a", "docker.io/library/../x"} {
		if _, e := tracker.start(&l, proxy.Policy{}, image, "", run); e == nil {
			t.Fatal("invalid pull", image)
		}
	}
	const name = "quay.io/team/example:tag"
	if _, e := tracker.start(&l, proxy.Policy{}, name, "@removed", run); e == nil {
		t.Fatal("missing proxy permitted")
	}
	job, e := tracker.start(&l, proxy.Policy{}, name, "@direct", run)
	if e != nil {
		t.Fatal(e)
	}
	<-tracker.done
	state := tracker.status()
	b, _ := json.Marshal(state)
	if state.Error == "" || !state.Done || state.Canceled || strings.Contains(string(b), "private detail") {
		t.Fatal(state)
	}
	next, e := tracker.start(&l, proxy.Policy{}, name, "", func(context.Context, engine.Request) (any, error) { return "ok", nil })
	if e != nil || next.ID == job.ID {
		t.Fatal(next, e)
	}
	<-tracker.done
	if got := tracker.status(); got.Error != "" || !got.Done || got.Canceled || got.Image != name {
		t.Fatal(got)
	}
}
func TestTransferShutdown(t *testing.T) {
	var tracker transferTracker
	var l lane
	_, e := tracker.start(&l, proxy.Policy{}, "docker.io/library/sample:stable", "@direct", func(ctx context.Context, q engine.Request) (any, error) { <-ctx.Done(); return nil, ctx.Err() })
	if e != nil {
		t.Fatal(e)
	}
	tracker.shutdown()
	if got := tracker.status(); !got.Done || !got.Canceled {
		t.Fatal(got)
	}
	if !l.write.TryLock() {
		t.Fatal("lock leaked")
	}
	l.write.Unlock()
}

func TestShortPullThenCreate(t *testing.T) {
	for image, want := range map[string]string{" nginx ": "docker.io/library/nginx:latest", "deluan/navidrome:latest": "docker.io/deluan/navidrome:latest", "example.org:5000/foo:1": "example.org:5000/foo:1"} {
		var tr transferTracker
		id := strings.Repeat("a", 64)
		j, err := tr.start(new(lane), proxy.Policy{}, image, "", func(ctx context.Context, q engine.Request) (any, error) {
			if q.Image != want {
				t.Error(q.Image)
			}
			step(ctx, "检查镜像")
			return "sha256:" + id, nil
		})
		if err != nil || j.Image != want {
			t.Fatal(j, err)
		}
		<-tr.done
		got := tr.status()
		b, _ := json.Marshal(got)
		if got.ImageID != id || !got.Done || got.Error != "" || !strings.Contains(string(b), "检查镜像") || !strings.Contains(string(b), "拉取完成") {
			t.Fatal(string(b))
		}
	}
}

func TestPullReplay(t *testing.T) {
	const image = "docker.io/library/sample@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const endpoint = "http://proxy.example:8080"
	policy := proxy.Policy{View: proxy.View{Profiles: []proxy.Profile{{Name: "saved", Endpoint: endpoint, Default: true, Timeout: 35}}}}
	for _, choice := range []string{"", "@direct", "@saved", "http://temporary.example:9090"} {
		t.Run(choice, func(t *testing.T) {
			var tracker transferTracker
			var l lane
			var requests []engine.Request
			run := func(ctx context.Context, q engine.Request) (any, error) {
				requests = append(requests, q)
				if len(requests) == 1 {
					return nil, context.DeadlineExceeded
				}
				return "ok", nil
			}
			job, err := tracker.start(&l, policy, image, choice, run)
			if err != nil {
				t.Fatal(err)
			}
			<-tracker.done
			state := tracker.status()
			raw, _ := json.Marshal(state)
			if !strings.Contains(state.Error, "超时") || strings.Contains(string(raw), "example:") {
				t.Fatal("timeout not classified or proxy leaked")
			}
			if _, err = tracker.retry(&l, policy, "stale", run); err == nil {
				t.Fatal("stale retry")
			}
			if choice == "@saved" {
				if _, err = tracker.retry(&l, proxy.Policy{}, job.ID, run); err == nil {
					t.Fatal("removed profile silently switched connection")
				}
			}
			next, err := tracker.retry(&l, policy, job.ID, run)
			if err != nil || next.ID == job.ID {
				t.Fatal(err)
			}
			<-tracker.done
			if len(requests) != 2 || requests[0].Image != image || requests[1].Image != image || requests[0].Proxy != requests[1].Proxy || tracker.retryChoice != "" || tracker.expiry != nil {
				t.Fatal("retry changed target, connection, or retained transient data")
			}
			if _, err = tracker.retry(&l, policy, next.ID, run); err == nil {
				t.Fatal("successful pull retried")
			}
		})
	}
}
func TestRejectExpiredOrPushRetry(t *testing.T) {
	var tracker transferTracker
	var l lane
	run := func(context.Context, engine.Request) (any, error) { return nil, errors.New("failed") }
	j, err := tracker.start(&l, proxy.Policy{}, "example/demo", "http://temporary.example:9000", run)
	if err != nil {
		t.Fatal(err)
	}
	<-tracker.done
	tracker.expiry.Stop()
	tracker.expireTemporary(j.ID)
	if _, err = tracker.retry(&l, proxy.Policy{}, j.ID, run); err == nil {
		t.Fatal("expired temporary proxy retried")
	}
	tracker.current = imageTransfer{ID: "push", Done: true, Push: true, Error: "failed"}
	tracker.retryChoice = ""
	if _, err = tracker.retry(&l, proxy.Policy{}, "push", run); err == nil {
		t.Fatal("push retried")
	}
	for _, q := range []projectRequest{
		{Job: "push", Request: engine.Request{Action: "image-pull-retry", Image: "example/demo"}},
		{Job: "push", Request: engine.Request{Action: "image-pull-retry", Proxy: "@direct"}},
		{Request: engine.Request{Action: "image-pull-retry"}},
	} {
		if _, err = route(context.Background(), q); !errors.Is(err, engine.ErrInvalid) {
			t.Fatal("unexpected replay parameters accepted")
		}
	}
}
