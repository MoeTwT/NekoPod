package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/MoeTwT/NekoPod/internal/engine"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var lifecycleMu sync.RWMutex

// This endpoint is local to the package scripts. The public CGI always posts to /.
func lifecycle(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || (r.URL.Path != "/lifecycle/start" && r.URL.Path != "/lifecycle/stop") {
		http.NotFound(w, r)
		return
	}
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	stop := r.URL.Path == "/lifecycle/stop"
	if err := transition(ctx, stop); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := vmLifecycle(ctx, stop); err != nil {
		if stop {
			_ = transition(ctx, false)
		}
		http.Error(w, err.Error(), 500)
		return
	}
	w.WriteHeader(204)
}
func transition(ctx context.Context, stop bool) error {
	const checkpoint = "data/resume.json"

	raw, err := os.ReadFile(checkpoint)
	if err != nil && !os.IsNotExist(err) {
		return errors.New("unable to transition containers")
	}
	var ids []string
	if len(raw) > 0 && json.Unmarshal(raw, &ids) != nil {
		return errors.New("unable to transition containers")
	}
	if stop {
		list, e := engine.Run(ctx, nil, "ps", "--filter", "status=running", "--no-trunc", "--quiet")
		if e != nil {
			return errors.New("unable to transition containers")
		}
		seen := map[string]bool{}
		for _, id := range ids {
			seen[id] = true
		}
		running := strings.Fields(list)
		for _, id := range running {
			if !seen[id] {
				ids = append(ids, id)
			}
		}
		b, _ := json.Marshal(ids)
		if os.WriteFile(checkpoint+".tmp", b, 0600) != nil || os.Rename(checkpoint+".tmp", checkpoint) != nil {
			return errors.New("unable to transition containers")
		}
		if len(running) > 0 {
			if _, e = engine.Run(ctx, nil, append([]string{"stop", "--ignore"}, running...)...); e != nil {
				return errors.New("unable to transition containers")
			}
		}
	} else {
		for _, id := range ids {
			args, e := (engine.Request{Action: "start", Target: id}).Args()
			if e != nil {
				return errors.New("unable to transition containers")
			}
			if _, e = engine.Run(ctx, nil, args...); e != nil {
				return errors.New("unable to transition containers")
			}
		}
		if e := os.Remove(checkpoint); e != nil && !os.IsNotExist(e) {
			return errors.New("unable to transition containers")
		}
	}
	return nil
}
