package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

const grantDir = "/var/packages/NekoPod/var/private-mcp"

var grantID = regexp.MustCompile("^[a-f0-9]{24}$")
var tokenPattern = regexp.MustCompile("^np_([a-f0-9]{24})_[a-f0-9]{64}$")

type grant struct {
	ID, Name string
	Expires  int64
	Digest   string `json:",omitempty"`
}

func newGrant(dir, name string, hours int) (grant, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 48 || strings.ContainsAny(name, "\r\n\x00") || hours < 1 || hours > 720 {
		return grant{}, "", errors.New("invalid grant")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return grant{}, "", e
	}
	items, e := os.ReadDir(dir)
	if e != nil || len(items) >= 64 {
		return grant{}, "", errors.New("grant limit")
	}
	var b [44]byte
	if _, e = rand.Read(b[:]); e != nil {
		return grant{}, "", e
	}
	id := hex.EncodeToString(b[:12])
	token := "np_" + id + "_" + hex.EncodeToString(b[12:])
	g := grant{id, name, time.Now().Add(time.Duration(hours) * time.Hour).Unix(), fmt.Sprintf("%x", sha256.Sum256([]byte(token)))}
	f, e := os.OpenFile(filepath.Join(dir, id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return grant{}, "", e
	}
	e = json.NewEncoder(f).Encode(g)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		os.Remove(filepath.Join(dir, id))
		return grant{}, "", e
	}
	g.Digest = ""
	return g, token, nil
}
func lookup(dir, id string) (grant, bool) {
	if !grantID.MatchString(id) {
		return grant{}, false
	}
	raw, e := os.ReadFile(filepath.Join(dir, id))
	var g grant
	if e != nil || json.Unmarshal(raw, &g) != nil || g.ID != id {
		return grant{}, false
	}
	return g, true
}
func allowedToken(dir, token string, now int64) bool {
	m := tokenPattern.FindStringSubmatch(token)
	if m == nil {
		return false
	}
	g, ok := lookup(dir, m[1])
	if !ok || now >= g.Expires {
		return false
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
	return subtle.ConstantTimeCompare([]byte(g.Digest), []byte(sum)) == 1
}
func grantAPI(raw []byte) {
	var q struct {
		Action, ID, Name string
		Hours            int
	}
	if json.Unmarshal(raw, &q) != nil {
		reject(400)
		return
	}
	var result any
	switch q.Action {
	case "issue":
		g, token, e := newGrant(grantDir, q.Name, q.Hours)
		if e != nil {
			reject(422)
			return
		}
		result = map[string]any{"grant": g, "token": token}
	case "revoke":
		if !grantID.MatchString(q.ID) || os.Remove(filepath.Join(grantDir, q.ID)) != nil {
			reject(400)
			return
		}
		result = true
	case "list":
		items, e := os.ReadDir(grantDir)
		if e != nil && !os.IsNotExist(e) {
			reject(500)
			return
		}
		grants := []grant{}
		for _, f := range items {
			if g, ok := lookup(grantDir, f.Name()); ok {
				g.Digest = ""
				grants = append(grants, g)
			}
		}
		result = grants
	default:
		reject(400)
		return
	}
	fmt.Print("Status: 200 OK\r\n\r\n")
	json.NewEncoder(os.Stdout).Encode(result)
}

// The client cannot choose the local operation, request body or forwarded headers.
func summary(cl *http.Client) {
	token := os.Getenv("HTTP_X_NEKOPOD_TOKEN")
	if !allowedToken(grantDir, token, time.Now().Unix()) {
		reject(401)
		return
	}
	res, e := cl.Post("http://local/", "application/json", bytes.NewBufferString(`{"Action":"status"}`))
	if e != nil {
		reject(503)
		return
	}
	defer res.Body.Close()
	var s engine.Snapshot
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&s) != nil {
		reject(503)
		return
	}
	if !allowedToken(grantDir, token, time.Now().Unix()) {
		reject(401)
		return
	}
	fmt.Print("Status: 200 OK\r\n\r\n")
	json.NewEncoder(os.Stdout).Encode(redact(s))
}
func redact(s engine.Snapshot) map[string]any {
	running, paused, failed := 0, 0, 0
	for _, c := range s.Containers {
		switch c.State {
		case "running":
			running++
		case "paused":
			paused++
		case "exited", "stopped":
			failed++
		}
	}
	return map[string]any{"podman": s.Info.Version.Version, "cgroup": s.Info.Host.CgroupVersion, "seccomp": s.Info.Host.Security.SeccompEnabled, "apparmor": s.Info.Host.Security.ApparmorEnabled, "total": len(s.Containers), "running": running, "paused": paused, "stopped": failed, "images": len(s.Images), "networks": len(s.Networks), "volumes": len(s.Volumes), "pods": len(s.Pods)}
}
