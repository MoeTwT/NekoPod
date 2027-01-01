package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/registry"
)

func TestRegistryAPI(t *testing.T) {
	t.Chdir(t.TempDir())
	const host = "registry.example"
	l := registry.Login{Username: token(), Password: token()}
	v, e := accounts.Update("", host, &l)
	if e != nil {
		t.Fatal(e)
	}
	send := func(q projectRequest, want int) string {
		t.Helper()
		raw, e := json.Marshal(q)
		if e != nil {
			t.Fatal(e)
		}
		w := httptest.NewRecorder()
		api(w, httptest.NewRequest("POST", "/", strings.NewReader(string(raw))))
		body := w.Body.String()
		if strings.Contains(body, l.Username) || strings.Contains(body, l.Password) {
			t.Fatal("exposed login")
		}
		if w.Code != want {
			t.Fatal(q.Action, w.Code)
		}
		return body
	}
	q := projectRequest{Request: engine.Request{Action: "registry-accounts"}}
	if !strings.Contains(send(q, 200), host) {
		t.Fatal("missing registry")
	}
	q.Login = &l
	send(q, 400)
	q.Registry = host
	q.Action = "registry-login"
	send(q, 422) // Stale revision.
	q.Revision = v.Revision
	send(q, 422) // Missing replacement confirmation.
	q.Confirm = host
	q.Proxy = "@missing"
	send(q, 422)
	q.Registry = "https://registry.example/team"
	send(q, 422)
	q.Action = "registry-logout"
	q.Registry = host
	send(q, 400)
	q.Login = nil
	q.Proxy = ""
	q.Confirm = "other.example"
	send(q, 400)
	if got, e := accounts.ForImage(host + "/team/app"); e != nil || got == nil || *got != l {
		t.Fatal("modified on failure")
	}
	q.Confirm = host
	native.write.Lock()
	_, e = route(t.Context(), q)
	native.write.Unlock()
	if e == nil {
		t.Fatal("logout during active write")
	}
	if strings.Contains(send(q, 200), host) {
		t.Fatal("logout failed")
	}
	send(q, 422)
}
