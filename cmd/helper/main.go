package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/tcpproxy"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var podMu sync.Mutex
var slots = make(chan struct{}, 3)

func api(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/lifecycle/start" || r.URL.Path == "/lifecycle/stop" {
		lifecycle(w, r)
		return
	}
	lifecycleMu.RLock()
	defer lifecycleMu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	if (r.URL.Path != "/" && r.URL.Path != "/folders") || r.Method != "POST" {
		http.Error(w, "invalid", 400)
		return
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		http.Error(w, "busy", 429)
		return
	}
	var q projectRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, engine.MaxBody))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF ||
		q.Managed != nil || (q.Spec != nil && q.Spec.Managed != nil) ||
		(q.Login != nil && q.Action != "registry-login") ||
		(q.CertificatePEM != "" && q.Action != "registry-ca-preview" && q.Action != "registry-ca-save") {
		http.Error(w, "invalid", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 95*time.Second)
	defer cancel()
	var v any
	var e error
	if r.URL.Path == "/folders" {
		if !native.write.TryLock() {
			e = errors.New("当前引擎有任务正在执行")
		} else {
			defer native.write.Unlock()
			v, e = shares.changeFolder(q)
			engine.Audit("project-folder", "", e == nil)
		}
	} else {
		v, e = route(ctx, q)
		history.record(q, e)
	}
	if e != nil {
		code := 422
		if errors.Is(e, engine.ErrInvalid) {
			code = 400
		}
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
		return
	}
	json.NewEncoder(w).Encode(v)
}
func local(ctx context.Context, q engine.Request) (any, error) {
	var v any
	var e error
	if q.Action == "status" {
		v, e = engine.Status(ctx)
	} else {
		var args []string
		args, e = q.Args()
		if e == nil && q.Action == "create" {
			e = engine.DetectLimits().Check(q)
			if e == nil {
				e = shares.checkRequest(q)
			}
		}
		if e == nil {
			if (q.Action == "create" && q.Pod != "") || q.Action == "pod-rm" || q.Action == "pod-start" || q.Action == "pod-stop" {
				podMu.Lock()
				defer podMu.Unlock()
				e = engine.CheckPod(ctx, q)
			}
			if q.Action == "network-create" && q.Managed == nil {
				args, e = engine.BridgeArgs(ctx, q)
			}
			if q.Managed == nil && (q.Action == "pod-create" || q.Action == "create" && q.Pod == "") && q.Network != "none" {
				var nets []engine.Network
				nets, e = engine.Networks(ctx)
				if e == nil {
					e = checkPrimaryNetwork(nets, q)
				}
			}
			if q.Action == "pull" {
				v, e = pullImage(ctx, q, args)
			} else if e == nil {
				v, e = engine.Run(ctx, nil, args...)
			}
		}
		engine.Audit(q.Action, q.Target, e == nil)
	}
	return v, e
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "subnet" {
		p, e := engine.PickSubnet(os.Stdin)
		if e != nil {
			log.Fatal(e)
		}
		fmt.Println(p)
		return
	}
	if os.Geteuid() != 0 {
		log.Fatal("requires root")
	}
	if len(os.Args) > 1 {
		var err error
		switch {
		case len(os.Args) == 2 && os.Args[1] == "tcp-hook":
			err = tcpproxy.Hook(os.Stdin)
		case len(os.Args) == 3 && os.Args[1] == "tcp-serve":
			err = tcpproxy.Serve(os.Args[2])
		default:
			log.Fatal("invalid helper command")
		}
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := tcpproxy.Install(); err != nil {
		log.Fatal(err)
	}
	g, e := user.LookupGroup("NekoPod")
	if e != nil {
		log.Fatal(e)
	}
	gid, e := strconv.Atoi(g.Gid)
	if e != nil || gid <= 0 {
		log.Fatal("invalid NekoPod group")
	}
	dir := "/run/nekopod"
	if e = os.Chown(dir, 0, gid); e != nil {
		log.Fatal(e)
	}
	if e = os.Chmod(dir, 0710); e != nil {
		log.Fatal(e)
	}
	if e = os.Remove(engine.Socket); e != nil && !os.IsNotExist(e) {
		log.Fatal(e)
	}
	ln, e := net.Listen("unix", engine.Socket)
	if e != nil {
		log.Fatal(e)
	}
	defer ln.Close()
	if e = os.Chown(engine.Socket, 0, gid); e != nil {
		log.Fatal(e)
	}
	if e = os.Chmod(engine.Socket, 0660); e != nil {
		log.Fatal(e)
	}
	srv := http.Server{Handler: http.HandlerFunc(api), ReadTimeout: 8 * time.Second, WriteTimeout: 100 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	stopped := make(chan struct{})
	go func() {
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		lifecycleMu.Lock()
		transfers.shutdown()
		lifecycleMu.Unlock()
		close(stopped)
	}()
	if err := srv.Serve(ln); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-stopped
}
