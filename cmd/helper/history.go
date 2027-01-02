package main

import (
	"regexp"
	"sync"
	"time"
)

// A bounded, process-local operations log for DSM administrators. Never keep a
// request, raw error, container output, or credentials in a history entry.
type historyEntry struct {
	ID, Action, Target, State string
	Time                      int64
	Progress                  *taskProgress `json:",omitempty"`
}
type operationHistory struct {
	mu      sync.Mutex
	entries []historyEntry
}

var history operationHistory

const historyLimit = 100

func (h *operationHistory) list() []historyEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]historyEntry{}, h.entries...)
}
func (h *operationHistory) add(id, action, target, state string, progress *taskProgress) {
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := historyEntry{id, action, target, state, time.Now().Unix(), progress}
	h.entries = append([]historyEntry{entry}, h.entries[:min(len(h.entries), historyLimit-1)]...)
}
func (h *operationHistory) finish(id string, failed, canceled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.entries {
		if h.entries[i].ID != id {
			continue
		}
		state := "success"
		if canceled {
			state = "canceled"
		} else if failed {
			state = "failed"
		}
		h.entries[i].State = state
		return
	}
}

var logName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,95}$`)

func (h *operationHistory) record(q projectRequest, err error) {
	switch q.Action {
	case "project-save", "project-export", "create", "start", "stop", "restart", "rm", "rmi", "pause", "unpause", "container-rebuild", "network-create", "network-connect", "network-disconnect", "network-rm", "volume-create", "volume-rm", "pod-create", "pod-start", "pod-stop", "pod-rm":
	default:
		return
	}
	target := q.Target
	if !logName.MatchString(target) {
		target = ""
	}
	state := "success"
	if err != nil {
		state = "failed"
	}
	h.add(token(), q.Action, target, state, nil)
}
