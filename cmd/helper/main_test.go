package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidRequest(t *testing.T) {
	for _, b := range []string{`{"Action":"status","Mode":"remote"}`, `{"Action":"status","Managed":{}}`, `{"Action":"exec"}`, `{"Action":"status","extra":true}`, `{"Action":"rm","Target":"--all"}`, `{"Action":"status"}{}`, strings.Repeat(" ", (256<<10)+1) + `{}`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(b))
		w := httptest.NewRecorder()
		api(w, r)
		if w.Code != 400 {
			t.Error(w.Code)
		}
	}
}
