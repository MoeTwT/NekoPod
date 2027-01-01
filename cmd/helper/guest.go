package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

// Only this executable in the guest opens the private virtio channel. The
// protocol transports structured operations, never arbitrary command lines.
type reply struct {
	Result json.RawMessage
	Error  string
}

const hello = "nekopod-vm/1"

func guest() {
	port, err := os.OpenFile("/dev/vport0p1", os.O_RDWR, 0)
	if err != nil {
		log.Fatal(err)
	}
	defer port.Close()
	if err := guestReady(); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintln(port, hello)
	in := bufio.NewScanner(port)
	in.Buffer(make([]byte, 4096), engine.MaxBody*2)
	for in.Scan() {
		var q engine.Request
		if json.Unmarshal(in.Bytes(), &q) != nil || q.Mode != "enhanced" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
		var result any
		if q.Action == "vm-stop" {
			err = transition(ctx, true)
			result = true
		} else {
			result, err = local(ctx, q)
		}
		cancel()
		var r reply
		if err != nil {
			r.Error = err.Error()
		} else {
			r.Result, _ = json.Marshal(result)
		}
		if json.NewEncoder(port).Encode(r) != nil || (q.Action == "vm-stop" && err == nil) {
			return
		}
	}
	// A lost host channel should not leave the disk mounted indefinitely.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_ = transition(ctx, true)
}

func guestReady() error {
	b, e := os.ReadFile("/sys/fs/cgroup/cgroup.controllers")
	if e != nil {
		return e
	}
	for _, c := range []string{"cpu", "memory", "pids"} {
		if !strings.Contains(" "+strings.TrimSpace(string(b))+" ", " "+c+" ") {
			return fmt.Errorf("missing %s controller", c)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	s, err := engine.Status(ctx)
	if err != nil {
		return err
	}
	if !s.Info.Host.Security.SeccompEnabled || s.Info.Host.CgroupVersion != "v2" {
		return errors.New("guest security prerequisites unavailable")
	}
	return transition(ctx, false)
}
