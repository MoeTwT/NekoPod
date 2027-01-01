package engine

import (
	"strings"
	"testing"
)

func TestShareArguments(t *testing.T) {
	q := Request{Action: "create", Target: "test", Image: strings.Repeat("a", 64), Network: "none", Shares: []ShareMount{{Source: "/volume1/媒体 目录", Target: "/mnt/media"}, {Source: "/volume2/output", Target: "/data", Writable: true}}}
	args, e := q.Args()
	if e != nil {
		t.Fatal(e)
	}
	joined := strings.Join(args, " ")
	for _, s := range []string{"src=/volume1/媒体 目录,dst=/mnt/media,bind-nonrecursive,bind-propagation=private,nodev,nosuid,ro", "src=/volume2/output,dst=/data,bind-nonrecursive,bind-propagation=private,nodev,nosuid,rw"} {
		if !strings.Contains(joined, s) {
			t.Fatal(args)
		}
	}
	for _, bad := range []string{"/volume1", "/volume1/../etc", "/volume1/@NekoPod", "/volume1/media,rw", "/volume1/.system", "/volume1/media/", "/volume1/media:Z", "/volume1/media\n", "/etc/passwd", "/volume2//media", "/volume1/media/./backup"} {
		if SharePath(bad) {
			t.Fatal(bad)
		}
	}
	q.Volume = "cache"
	for _, target := range []string{"/mnt", "/data/a", "/data"} {
		q.Mount = target
		if _, e = q.Args(); e == nil {
			t.Fatal(target)
		}
	}
	q.Mount = "/srv"
	q.Shares[0].Target = "/etc"
	if _, e = q.Args(); e == nil {
		t.Fatal("allowed unsafe destination")
	}
}
