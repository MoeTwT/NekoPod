package engine

import (
	"os"
	"strings"
	"testing"
)

func TestContainerLogStreams(t *testing.T) {
	t.Chdir(t.TempDir())
	args, e := (Request{Action: "logs", Target: strings.Repeat("a", 64)}).Args()
	if e != nil {
		t.Fatal(e)
	}
	for _, failure := range []bool{false, true} {
		script := "#!/bin/sh\necho first\necho second >&2\n"
		if failure {
			script += "exit 1\n"
		}
		if err := os.WriteFile("nekopod", []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		got, err := Run(t.Context(), nil, args...)
		if failure {
			if err == nil || got != "" || strings.Contains(err.Error(), "second") {
				t.Fatal("leaked output from failed log reader")
			}
		} else if err != nil || got != "first\nsecond" {
			t.Fatal(got, err)
		}
	}
}
