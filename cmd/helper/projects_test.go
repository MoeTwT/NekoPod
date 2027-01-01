package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
)

const labCompose = `services:
  site:
    image: busybox:1.37.0
    ports: ["127.0.0.1:39378:8080"]
    volumes: [content:/data]
    command: [sh, -c, "test -f /data/check || echo preserved >/data/check; exec httpd -f -p 8080 -h /data"]
  reader:
    image: busybox:1.37.0
    depends_on: [site]
    command: [sh, -c, "wget -qO- http://site:8080/check && exec sleep 900"]
volumes:
  content:
`

func TestProjectStorage(t *testing.T) {
	t.Chdir(t.TempDir())
	{
		q := projectRequest{Request: engine.Request{Action: "project-save", Target: "demo"}, Files: compose.Files{YAML: "unfinished", EnvFile: "TEST=hidden"}}
		v, e := route(t.Context(), q)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = route(t.Context(), q); e == nil {
			t.Fatal("accepted stale write")
		}
		q.Revision = v.(summary).Revision
		if _, e = route(t.Context(), q); e != nil {
			t.Fatal(e)
		}
		q.Action = "project-list"
		v, e = route(t.Context(), q)
		raw, _ := json.Marshal(v)
		if e != nil || strings.Contains(string(raw), "hidden") || strings.Contains(string(raw), "unfinished") {
			t.Fatal(e)
		}
		st, e := os.Stat("data/projects/demo.json")
		if e != nil || st.Mode().Perm() != 0600 {
			t.Fatal(e)
		}
		q.Action = "project-get"
		q.Target = "../demo"
		if _, e = route(t.Context(), q); e == nil {
			t.Fatal("accepted path")
		}
	}
}

func TestNativeCompose(t *testing.T) {
	dir := os.Getenv("NEKOPOD_NATIVE_LAB")
	if dir == "" {
		t.Skip("requires a disposable native lab and preloaded busybox")
	}
	t.Chdir(dir)
	if _, err := os.Stat("lab-only"); err != nil {
		t.Fatal(err)
	}
	t.Helper()
	q := projectRequest{Request: engine.Request{Target: "webtest"}, Files: compose.Files{YAML: labCompose, Override: "services: {reader: {cpuset: '0', cpu_shares: 512}}"}}
	call := func(a string) any {
		t.Helper()
		q.Action = "project-" + a
		v, e := route(context.Background(), q)
		if e != nil {
			t.Fatal(a, e)
		}
		return v
	}
	run := func(a string, want string) {
		t.Helper()
		if a == "save" {
			q.Revision = call(a).(summary).Revision
			return
		}
		j := call(a).(job)
		for !j.Done {
			time.Sleep(150 * time.Millisecond)
			q.Job = j.ID
			j = call("job").(job)
		}
		if want == "" && j.Error != "" || !strings.Contains(j.Error, want) {
			t.Fatal(a, j.Error)
		}
		t.Log("project", a, j.Error)
		if a != "purge" {
			q.Revision = call("get").(record).Revision
		}
	}
	check := func() {
		t.Helper()
		cl := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
		res, e := cl.Get("http://127.0.0.1:39378/check")
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(b) != "preserved\n" {
			t.Fatal(string(b))
		}
		snap, e := (&operation{ctx: t.Context(), run: local}).snapshot()
		if e != nil {
			t.Fatal(e)
		}
		for _, c := range snap.Containers {
			if c.Service == "reader" {
				v, e := local(t.Context(), engine.Request{Action: "logs", Target: c.Id})
				if e != nil || !strings.HasSuffix(v.(string), "preserved") {
					t.Fatal("DNS", v, e)
				}
				return
			}
		}
		t.Fatal("missing reader")
	}
	run("save", "")
	run("deploy", "")
	check()
	run("stop", "")
	run("start", "")
	run("restart", "")
	check()
	q.Files.Override = "services: {reader: {command: [/no-such-app]}}"
	run("save", "")
	run("deploy", "已恢复原部署")
	check()
	q.Files.Override = "services: {reader: {mem_limit: 64m}}"
	run("save", "")
	run("deploy", "")
	run("rollback", "")
	check()
	q.Confirm = q.Target
	run("down", "")
	q.Files.YAML = strings.Replace(labCompose, "test -f /data/check || echo preserved >/data/check; ", "", 1)
	run("save", "")
	run("deploy", "")
	check()
	run("purge", "")
}
