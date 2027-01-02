package engine

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// TransferProgress carries only recognized Podman events. Current and Total
// are approximate bytes for one layer, converted from rounded display units.
// A short transfer may only emit Done. A pipe may only report layer IDs.
type TransferProgress struct {
	Stage, Layer   string
	Current, Total int64
	Done, Cached   bool
}

type progressKey struct{}

// WithProgress enables reporting for pull/push only. The callback is synchronous
// and must not block. Concurrent commands may invoke the same callback.
func WithProgress(ctx context.Context, report func(TransferProgress)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}

// Podman 5.8 uses stderr for its progress display, and suppresses layer
// counters if stderr isn't a terminal. Attach a fresh PTY to stderr only:
// no controlling terminal, no input, no mixing with stdout's verified ID.
// Kernels without PTY support still get non-interactive progress events.
func progressTerminal() (master, slave *os.File) {
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil
	}
	master = os.NewFile(uintptr(fd), "progress")
	if master.SetReadDeadline(time.Time{}) != nil || unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0) != nil {
		master.Close()
		return nil, nil
	}
	peer, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCGPTPEER, unix.O_WRONLY|unix.O_CLOEXEC|unix.O_NOCTTY)
	if errno != 0 {
		master.Close()
		return nil, nil
	}
	slave = os.NewFile(peer, "podman-stderr")
	if unix.IoctlSetWinsize(int(peer), unix.TIOCSWINSZ, &unix.Winsize{Row: 256, Col: 180}) != nil {
		master.Close()
		slave.Close()
		return nil, nil
	}
	return master, slave
}

// transferError is constructed exclusively from literal classifications below.
// It remains safe to classify even when other proxy errors must be discarded.
type transferError string

const transferTimeout transferError = "network timeout"

func (e transferError) Error() string { return string(e) }

func runProgress(cmd *exec.Cmd, report func(TransferProgress)) error {
	report(TransferProgress{Stage: "connecting"})
	if i := slices.Index(cmd.Args, "--quiet"); i >= 0 {
		cmd.Args = slices.Delete(cmd.Args, i, i+1)
	}
	// Bound cleanup if a descendant retained a pipe or the terminal.
	cmd.WaitDelay = 2 * time.Second
	p := &progressWriter{report: report}
	master, slave := progressTerminal()
	var err error
	if master == nil {
		cmd.Stderr = p
		err = cmd.Run()
	} else {
		defer master.Close()
		err = startWithTerminal(cmd, master, slave, p)
	}
	p.commit()
	if err != nil && p.reason != "" {
		return transferError(p.reason)
	}
	return err
}

func startWithTerminal(cmd *exec.Cmd, master, slave *os.File, dst io.Writer) error {
	cmd.Stderr = slave
	err := cmd.Start()
	slave.Close()
	if err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Linux returns EIO after the last slave closes. Only cmd.Wait
		// determines success; a display failure must not fail a pull.
		_, _ = io.Copy(dst, master)
	}()
	err = cmd.Wait()
	_ = master.SetReadDeadline(time.Now().Add(time.Second))
	<-done
	return err
}

type progressWriter struct {
	report    func(TransferProgress)
	lastStage string
	layers    map[string]TransferProgress
	line      []byte
	reason    string
	discard   bool
}

// Never forward raw output (may contain login data, redirects, proxy URLs
// or registry-supplied errors). Keep draining even for oversized lines.
func (p *progressWriter) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		i := bytes.IndexAny(b, "\r\n")
		chunk := b
		if i >= 0 {
			chunk = b[:i]
		}
		if len(p.line)+len(chunk) > 4096 {
			p.discard = true
		}
		if !p.discard {
			p.line = append(p.line, chunk...)
		}
		if i < 0 {
			break
		}
		p.commit()
		b = b[i+1:]
	}
	return n, nil
}

var (
	control    = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
	layerLine  = regexp.MustCompile(`^Copying blob ([a-f0-9]{12}) (?:\[[=> -]+\] ([0-9]{1,4}(?:\.[0-9])?)(b|[KMGT]iB) / ([0-9]{1,4}(?:\.[0-9])?)(b|[KMGT]iB)|done|skipped: already exists)(?: |$)`)
	pipeLayer  = regexp.MustCompile(`^Copying blob sha256:([a-f0-9]{12})[a-f0-9]{52}$`)
	configLine = regexp.MustCompile(`^Copying config (?:[a-f0-9]{10} |sha256:[a-f0-9]{64}$)`)
)

func displayBytes(value, unit string) int64 {
	n, _ := strconv.ParseFloat(value, 64)
	scale := map[string]float64{"b": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40}
	return int64(n * scale[unit])
}

// Podman redraws every visible layer on each tick, including cached layers.
// Keep the last sample per layer for this command only, bounded independently
// of the number of layers advertised by a registry.
func (p *progressWriter) emit(v TransferProgress) {
	switch {
	case v.Stage == "retry":
		clear(p.layers)
		p.reason = ""
	case v.Layer != "":
		if prev, ok := p.layers[v.Layer]; ok && prev == v {
			return
		} else if ok || len(p.layers) < 256 {
			if p.layers == nil {
				p.layers = make(map[string]TransferProgress)
			}
			p.layers[v.Layer] = v
		}
	case v.Stage == p.lastStage:
		return
	}
	p.lastStage = v.Stage
	p.report(v)
}

func (p *progressWriter) commit() {
	line := p.line
	p.line = p.line[:0]
	if p.discard || len(line) == 0 {
		p.discard = false
		return
	}
	s := strings.TrimSpace(control.ReplaceAllString(string(line), ""))
	switch {
	case s == "Getting image source signatures":
		p.emit(TransferProgress{Stage: "signatures"})
	case s == "Writing manifest to image destination" || s == "Writing manifest list to image destination":
		p.emit(TransferProgress{Stage: "manifest"})
	case configLine.MatchString(s):
		p.emit(TransferProgress{Stage: "config"})
	case strings.HasPrefix(s, "Copying blob "):
		if m := pipeLayer.FindStringSubmatch(s); m != nil {
			p.emit(TransferProgress{Stage: "layers", Layer: m[1]})
		} else if m := layerLine.FindStringSubmatch(s); m != nil {
			v := TransferProgress{Stage: "layers", Layer: m[1]}
			if m[2] != "" {
				v.Current, v.Total = displayBytes(m[2], m[3]), displayBytes(m[4], m[5])
				if v.Current > v.Total || v.Total == 0 {
					return
				}
			} else {
				v.Done = true
				v.Cached = strings.HasPrefix(s, "Copying blob "+v.Layer+" skipped:")
			}
			p.emit(v)
		}
	case strings.Contains(s, "Failed, retrying in "):
		p.emit(TransferProgress{Stage: "retry"})
	default:
		lower := strings.ToLower(s)
		for _, reason := range []string{"unauthorized", "denied:", "authentication required", "manifest unknown", "no image found in manifest list", "no space left on device", "toomanyrequests"} {
			if strings.Contains(lower, reason) {
				p.reason = reason
				return
			}
		}
		if p.reason == "" && (strings.Contains(lower, "i/o timeout") ||
			strings.Contains(lower, "tls handshake timeout") ||
			strings.Contains(lower, "context deadline exceeded") ||
			strings.Contains(lower, "connection timed out")) {
			p.reason = string(transferTimeout)
		}
	}
}
