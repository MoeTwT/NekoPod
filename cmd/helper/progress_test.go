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
	if v := snapshot(); v.Unit != "bytes" || v.Current != 7 || v.Total != 9 || v.MeasuredLayers != 1 || len(v.Logs) != 2 {
		t.Fatal("single layer or duplicate bytes", v)
	}
	b := engine.TransferProgress{Stage: "layers", Layer: "bbbbbbbbbbbb", Current: 1, Total: 8}
	p.transfer(b)
	p.transfer(b)
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: b.Layer})
	if v := snapshot(); v.Current != 8 || v.Total != 17 || v.MeasuredLayers != 2 || len(v.Logs) != 3 || !strings.Contains(v.Stage, "已知 2 层") {
		t.Fatal("parallel layer totals", v)
	}
	a.Current, a.Total, a.Done = 0, 0, true
	p.transfer(a)
	p.transfer(a)
	b.Current = 4
	p.transfer(b)
	if v := snapshot(); v.Unit != "bytes" || v.Current != 13 || v.Total != 17 || v.MeasuredLayers != 2 || len(v.Logs) != 4 {
		t.Fatal("missing completed layer or stale bytes", v)
	}
	p.transfer(engine.TransferProgress{Stage: "retry"})
	if v := snapshot(); v.Unit != "" || v.Total != 0 || v.MeasuredLayers != 0 || len(v.Layers) != 0 {
		t.Fatal("stale bytes on retry", v)
	}
	a.Cached = true
	p.transfer(a)
	if v := snapshot(); !strings.Contains(v.Logs[len(v.Logs)-1], "已复用") {
		t.Fatal("cache hit after retry")
	}
	step(ctx, "启动服务")
	p.finish("部署完成")
	step(ctx, "迟到")
	p.transfer(a)
	if v := snapshot(); v.Stage != "部署完成" || v.Total != 0 || len(v.Layers) != 0 {
		t.Fatal("changed after finish", v)
	}
}

func TestLayerSamplesSurviveTransferFailure(t *testing.T) {
	p := newTaskProgress("准备")
	snapshot := func() progressView {
		t.Helper()
		var v progressView
		b, err := json.Marshal(p)
		if err != nil || json.Unmarshal(b, &v) != nil {
			t.Fatal("invalid progress", err)
		}
		return v
	}
	a := engine.TransferProgress{Stage: "layers", Layer: "bbbbbbbbbbbb", Current: 3, Total: 7}
	b := engine.TransferProgress{Stage: "layers", Layer: "aaaaaaaaaaaa", Current: 5, Total: 8}
	p.transfer(a)
	p.transfer(b)
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "cccccccccccc", Done: true, Cached: true})
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "dddddddddddd"})
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "invalid", Total: 5})
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: b.Layer, Done: true})
	a.Current = 4
	p.transfer(a)
	p.finish("传输失败")
	p.transfer(engine.TransferProgress{Stage: "retry"})
	v := snapshot()
	if v.Stage != "传输失败" || v.Unit != "bytes" || v.Current != 12 || v.Total != 15 || v.MeasuredLayers != 2 {
		t.Fatal("lost final measured progress", v)
	}
	if len(v.Layers) != 4 || v.Layers[0].Layer != a.Layer || v.Layers[0].Current != 4 ||
		v.Layers[1].Layer != b.Layer || !v.Layers[1].Done || v.Layers[1].Current != 8 ||
		!v.Layers[2].Cached || v.Layers[3].Total != 0 {
		t.Fatal("incorrect final layer samples", v.Layers)
	}
}

func TestBoundedLayerSnapshots(t *testing.T) {
	p := newTaskProgress("准备")
	for i := range maxTaskLayers + 2 {
		p.transfer(engine.TransferProgress{Stage: "layers", Layer: fmt.Sprintf("%012x", i), Current: 1, Total: 2})
	}
	p.transfer(engine.TransferProgress{Stage: "config"})
	p.finish("传输失败")
	var v progressView
	b, err := json.Marshal(p)
	if err != nil || json.Unmarshal(b, &v) != nil || len(v.Layers) != maxTaskLayers || v.Total != 0 {
		t.Fatal("expected bounded per-layer samples without a stale byte counter in the config phase")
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

func TestTaskProgressUnknownLayers(t *testing.T) {
	p := newTaskProgress("准备")
	check := func(current, total int64, n int) {
		t.Helper()
		var v progressView
		b, err := json.Marshal(p)
		if err != nil || json.Unmarshal(b, &v) != nil || v.MeasuredLayers != n || v.Current != current || v.Total != total || (v.Unit == "bytes") != (n != 0) {
			t.Fatalf("invalid measured progress %s, %v", b, err)
		}
	}
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "000000000000"})
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "111111111111", Done: true})
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "222222222222", Total: 1<<63 - 1})
	check(0, 0, 0)
	a := engine.TransferProgress{Stage: "layers", Layer: "aaaaaaaaaaaa", Total: 200}
	b := engine.TransferProgress{Stage: "layers", Layer: "bbbbbbbbbbbb", Current: 20, Total: 100}
	p.transfer(a)
	p.transfer(b)
	check(20, 300, 2)
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: a.Layer, Done: true, Cached: true})
	check(20, 100, 1)
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: b.Layer, Done: true})
	check(0, 0, 0)
	p.transfer(engine.TransferProgress{Stage: "layers", Layer: "cccccccccccc", Current: 10, Total: 300})
	check(110, 400, 2)
	p.transfer(engine.TransferProgress{Stage: "config"})
	check(0, 0, 0)
}
