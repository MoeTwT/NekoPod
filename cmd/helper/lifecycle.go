package main

import (
	"context"
	"encoding/json"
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
	const checkpoint = "data/resume.json"
	fail := func() { http.Error(w, "unable to transition containers", 500) }
	raw, err := os.ReadFile(checkpoint)
	if err != nil && !os.IsNotExist(err) {
		fail()
		return
	}
	var ids []string
	if len(raw) > 0 && json.Unmarshal(raw, &ids) != nil {
		fail()
		return
	}
	if r.URL.Path == "/lifecycle/stop" {
		list, e := engine.Run(ctx, nil, "ps", "--filter", "status=running", "--no-trunc", "--quiet")
		if e != nil {
			fail()
			return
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
			fail()
			return
		}
		if len(running) > 0 {
			if _, e = engine.Run(ctx, nil, append([]string{"stop", "--ignore"}, running...)...); e != nil {
				fail()
				return
			}
		}
	} else {
		for _, id := range ids {
			args, e := (engine.Request{Action: "start", Target: id}).Args()
			if e != nil {
				fail()
				return
			}
			if _, e = engine.Run(ctx, nil, args...); e != nil {
				fail()
				return
			}
		}
		if e := os.Remove(checkpoint); e != nil && !os.IsNotExist(e) {
			fail()
			return
		}
	}
	w.WriteHeader(204)
}
