package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestProjectStatsScope(t *testing.T) {
	t.Chdir(t.TempDir())
	owner, running, stopped, other := strings.Repeat("a", 24), strings.Repeat("b", 64), strings.Repeat("c", 64), strings.Repeat("d", 64)
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = ps ]; then
 echo '[{"Id":"%s","State":"running","Labels":{"io.nekopod.project-id":"%s"}},{"Id":"%s","State":"exited","Labels":{"io.nekopod.project-id":"%s"}},{"Id":"%s","State":"running"}]'
 exit 0
fi
echo "$@" >>called
echo '[{"id":"%s","cpu_percent":"2.01%%","mem_usage":"35MB / 5GB","net_io":"2kB / 1kB"},{"id":"%s","cpu_percent":"15%%"}]'
`, running, owner, stopped, owner, other, running, other)
	if err := os.WriteFile("nekopod", []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if rows, err := ProjectStats(t.Context(), strings.Repeat("0", 24)); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	rows, err := ProjectStats(t.Context(), owner)
	if err != nil || len(rows) != 1 || rows[0] != (ProjectSample{running, "2.01%", "35MB", "2kB / 1kB"}) {
		t.Fatal(rows, err)
	}
	args, err := os.ReadFile("called")
	if err != nil || string(args) != "stats --no-stream --no-trunc --format json "+running+"\n" {
		t.Fatal(string(args), err)
	}
}
