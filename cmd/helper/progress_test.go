package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

func TestTaskProgress(t *testing.T) {
	p := newTaskProgress("准备部署")
	ctx := p.attach(t.Context())
	snapshot := func() progressView {
		t.Helper()
		var v progressView
		b, err := json.Marshal(p)
		if err != nil || json.Unmarshal(b, &v) != nil || v.Started <= 0 || v.Updated < v.Started {
			t.Fatal("invalid progress", err)
		}
		return v
	}
	step(ctx, "准备部署")
	step(ctx, "https://proxy.example")
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "invalid"})
	p.transfer(engine.TransferProgress{Stage: "unknown"})
	if len(snapshot().Logs) != 1 {
		t.Fatal("unsafe or duplicate stage")
	}
	a := engine.TransferProgress{Stage: "layers", Layer: "aaaaaaaaaaaa", Current: 7, Total: 9}
	p.transfer(a)
	p.transfer(a)
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "bbbbbbbbbbbb", Current: 1, Total: 8})
	if v := snapshot(); v.Unit != "bytes" || v.Current != 7 || v.Total != 9 || len(v.Logs) != 3 {
		t.Fatal("wrong layer or duplicate bytes", v)
	}
	a.Done = true
	p.transfer(a)
	p.transfer(a)
	if v := snapshot(); v.Unit != "bytes" || v.Current != 1 || v.Total != 8 || len(v.Logs) != 4 {
		t.Fatal("stale layer", v)
	}
	p.transfer(engine.TransferProgress{Stage: "retry"})
	a.Cached = true
	p.transfer(a)
	if v := snapshot(); !strings.Contains(v.Logs[len(v.Logs)-1], "已复用") {
		t.Fatal("cache hit after retry")
	}
	step(ctx, "启动服务")
	p.finish("部署完成")
	step(ctx, "迟到")
	p.transfer(a)
	if v := snapshot(); v.Stage != "部署完成" || v.Total != 0 {
		t.Fatal("changed after finish", v)
	}
}

func TestTaskProgressConcurrentAndBounded(t *testing.T) {
	p := newTaskProgress("准备")
	ctx := p.attach(t.Context())
	var wg sync.WaitGroup
	for i := range 3 {
		wg.Go(func() {
			for j := range 100 {
				step(ctx, fmt.Sprintf("服务 %d-%d", i, j))
				p.transfer(engine.TransferProgress{Stage: "layers", Layer: "123456abcdef"})
				if _, err := json.Marshal(p); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	p.finish("完成")
	if len(p.view.Logs) != maxTaskLogs || p.view.Total != 0 || p.view.Current != 0 {
		t.Fatal("invalid bounded history")
	}
}
