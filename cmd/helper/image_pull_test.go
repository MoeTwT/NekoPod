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
	for _, image := range []string{"-a", "local", "dir:/tmp/file", "https://example.invalid/a", "docker.io/library/../x"} {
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
