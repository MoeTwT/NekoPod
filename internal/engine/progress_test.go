package engine

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTransferEvents(t *testing.T) {
	const layer = "0123456789ab"
	var got []TransferProgress
	p := progressWriter{report: func(v TransferProgress) { got = append(got, v) }}
	// Mix visual updates, text from a non-TTY and arbitrary stderr. Feed
	// single bytes to exercise split control sequences and CRLF handling.
	data := "Getting image source signatures\r\n" +
		"Copying blob " + layer + " [==>------] 512.0KiB / 1.5MiB | 56.0 KiB/s\r" +
		"\x1b[1A\x1b[JCopying blob " + layer + " done   | \r\n" +
		"Copying blob " + layer + " skipped: already exists (found by TOC)\n" +
		"Copying blob " + layer + " [>--] 500.0b / 1.0KiB (skipped: 50.0b = 5%)\n" +
		"Copying blob " + layer + " [>--] 3.0MiB / 1.0MiB\n" +
		"Copying blob " + layer + " malicious\n" +
		"Copying config 0123456789 done | \n" +
		"\x1b[33mWARN\x1b[0m[0001] Failed, retrying in 1s ... (1/1). Error: " + rand.Text() + "\n" +
		"Copying blob sha256:" + layer + strings.Repeat("1", 52) + "\n" +
		"Copying config sha256:" + strings.Repeat("a", 64) + "\n" +
		strings.Repeat("x", 50000) + "Copying blob " + layer + " done\n" +
		"Writing manifest to image destination"
	for i := range len(data) {
		p.Write([]byte{data[i]})
	}
	p.commit()
	want := []TransferProgress{
		{Stage: "signatures"},
		{Stage: "layers", Layer: layer, Current: 512 << 10, Total: 1536 << 10},
		{Stage: "layers", Layer: layer, Done: true},
		{Stage: "layers", Layer: layer, Done: true, Cached: true},
		{Stage: "layers", Layer: layer, Current: 500, Total: 1024},
		{Stage: "config"}, {Stage: "retry"}, {Stage: "layers", Layer: layer},
		{Stage: "config"}, {Stage: "manifest"},
	}
	if !slices.Equal(got, want) || cap(p.line) > 8192 {
		t.Fatalf("events: %+v", got)
	}
}

func TestTransferBoundary(t *testing.T) {
	t.Chdir(t.TempDir())
	host, user, secret := "registry.example", rand.Text(), rand.Text()
	dest := host + "/app:v1"
	id := strings.Repeat("e", 64)
	args, e := (Request{Action: "pull", Image: dest}).Args()
	if e != nil {
		t.Fatal(e)
	}
	var got []TransferProgress
	ctx := WithProgress(t.Context(), func(v TransferProgress) { got = append(got, v) })
	run := func(body string) {
		t.Helper()
		const script = `#!/bin/sh
set -eu
for a in "$@"; do test "$a" != --quiet; done
cat /proc/self/fd/3 >&2
printf '\nCopying blob 1234567890ab done | \n' >&2
`
		if e := os.WriteFile("nekopod", []byte(script+body), 0700); e != nil {
			t.Fatal(e)
		}
		got = nil
	}
	pull := func(ctx context.Context) (string, error) { return RunRegistry(ctx, nil, args, host, user, secret, "") }
	run("echo " + id)
	out, e := pull(ctx)
	expected := []TransferProgress{{Stage: "connecting"}, {Stage: "layers", Layer: "1234567890ab", Done: true}}
	if e != nil || out != id || !slices.Equal(got, expected) || !slices.Contains(args, "--quiet") {
		t.Fatal("pull events or image ID", e, got)
	}
	run("printf 'sha256:" + id + "' >&4")
	out, e = PushImage(ctx, id, dest, host, user, secret, "", "")
	if e != nil || out != "sha256:"+id || !slices.Equal(got, expected) {
		t.Fatal("push events or digest", e, got)
	}
	run("echo 'Error: unauthorized' >&2;exit 1")
	if out, e := pull(ctx); out != "" || !errors.Is(e, ErrRegistryAuth) {
		t.Fatal("auth classification", e)
	}
	run("echo 'Error: manifest unknown' >&2;exit 1")
	if out, e := pull(ctx); out != "" || e == nil || e.Error() != "manifest unknown" {
		t.Fatal("manifest classification", e)
	}
	if _, e := RunRegistry(ctx, []string{"HTTP_PROXY=http://proxy.example"}, args, host, user, secret, ""); e == nil || e.Error() != "manifest unknown" {
		t.Fatal("lost safe classification behind proxy", e)
	}
	run("echo 'Error: upstream private details: i/o timeout' >&2;exit 1")
	if out, e := RunRegistry(ctx, []string{"HTTP_PROXY=http://proxy.example"}, args, host, user, secret, ""); out != "" || e != context.DeadlineExceeded {
		t.Fatal("timeout classification or unsafe error", e)
	}
	run("exit 1")
	if out, e := pull(ctx); out != "" || e == nil || strings.Contains(e.Error(), "auth") || !slices.Equal(got, expected) {
		t.Fatal("unsafe error")
	}
	run("echo ok")
	if out, e := RunRegistry(ctx, nil, []string{"login", host}, host, user, secret, ""); out != "" || e != nil || len(got) != 0 {
		t.Fatal("login progress")
	}
}

func TestTransferReportsBeforeCancellation(t *testing.T) {
	t.Chdir(t.TempDir())
	if e := os.WriteFile("nekopod", []byte("#!/bin/sh\necho 'Getting image source signatures' >&2\nexec sleep 12\n"), 0700); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	ctx = WithProgress(ctx, func(v TransferProgress) {
		if v.Stage == "signatures" {
			cancel()
		}
	})
	if _, e := Run(ctx, nil, "pull", "--quiet"); !errors.Is(e, context.Canceled) {
		t.Fatal("no live callback or cancellation", e)
	}
}

func TestTransferRedraw(t *testing.T) {
	var got []TransferProgress
	p := progressWriter{report: func(v TransferProgress) { got = append(got, v) }}
	frame := "Copying blob aaaaaaaaaaaa done | \rCopying blob bbbbbbbbbbbb [>--] 5.0b / 7.0b\r"
	p.Write([]byte(strings.Repeat(frame, 5) + "Failed, retrying in 1s\n" + frame + strings.Repeat("Copying config 0123456789 done | \n", 3)))
	want := []TransferProgress{
		{Stage: "layers", Layer: "aaaaaaaaaaaa", Done: true},
		{Stage: "layers", Layer: "bbbbbbbbbbbb", Current: 5, Total: 7},
		{Stage: "retry"},
		{Stage: "layers", Layer: "aaaaaaaaaaaa", Done: true},
		{Stage: "layers", Layer: "bbbbbbbbbbbb", Current: 5, Total: 7},
		{Stage: "config"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("redraws: %+v", got)
	}
}

func TestConcurrentTransferProgress(t *testing.T) {
	t.Chdir(t.TempDir())
	const script = `#!/bin/sh
echo "Copying blob $2 done | " >&2
echo ok
`
	if e := os.WriteFile("nekopod", []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	const ids = "12345678"
	for _, c := range ids {
		wg.Go(func() {
			layer := strings.Repeat(string(c), 12)
			var got []TransferProgress
			ctx := WithProgress(t.Context(), func(v TransferProgress) { got = append(got, v) })
			out, err := Run(ctx, nil, "pull", "--quiet", layer)
			if err != nil || out != "ok" || len(got) != 2 || got[1].Layer != layer {
				t.Errorf("transfer %s: %v %+v", layer, err, got)
			}
		})
	}
	wg.Wait()
}
