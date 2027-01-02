package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

const (
	maxTaskLogs   = 64
	maxTaskLayers = 256
)

type progressView struct {
	Stage, Unit      string
	Logs             []string
	Current, Total   int64
	Started, Updated int64
	MeasuredLayers   int         `json:",omitempty"`
	Layers           []layerView `json:",omitempty"`
}

type layerView struct {
	Layer          string
	Current, Total int64
	Done, Cached   bool
}

type taskProgress struct {
	mu       sync.Mutex
	view     progressView
	finished bool
	// Offsets preserve first-seen order across repeated Podman redraws.
	layers       map[string]int
	transferring bool
}

type taskProgressKey struct{}

func newTaskProgress(stage string) *taskProgress {
	p := &taskProgress{view: progressView{Started: time.Now().Unix(), Logs: []string{}}}
	p.setStage(stage, false)
	return p
}

func (p *taskProgress) MarshalJSON() ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Podman redraws several layers per tick. Sum the latest samples once
	// per poll, not on every redraw. Future layers and cache hits have no
	// measured size, so this is never a whole-image percentage.
	view := p.view
	if !p.transferring {
		return json.Marshal(view)
	}
	var active string
	for _, layer := range view.Layers {
		if layer.Cached || layer.Total == 0 {
			continue
		}
		view.Current += layer.Current
		view.Total += layer.Total
		view.MeasuredLayers++
		if !layer.Done {
			active = layer.Layer
		}
	}
	if active == "" {
		// Only unknown-size layers or processing remain. Don't show 100%.
		return json.Marshal(p.view)
	}
	view.Unit = "bytes"
	if p.finished {
		// A failed or canceled transfer keeps its last measured samples,
		// without replacing its final status with a running stage.
		return json.Marshal(view)
	}
	if view.MeasuredLayers == 1 {
		view.Stage = "传输镜像层 " + active
	} else {
		view.Stage = "传输镜像层（已知 " + strconv.Itoa(view.MeasuredLayers) + " 层）"
	}
	return json.Marshal(view)
}

func (p *taskProgress) attach(ctx context.Context) context.Context {
	return engine.WithProgress(context.WithValue(ctx, taskProgressKey{}, p), p.transfer)
}

// Only pass application labels and validated service/image names, never
// subprocess output, environment variables or raw errors to step or finish.
func step(ctx context.Context, stage string) {
	if p, _ := ctx.Value(taskProgressKey{}).(*taskProgress); p != nil {
		p.setStage(stage, false)
	}
}

func (p *taskProgress) finish(stage string) {
	if p != nil {
		p.setStage(stage, true)
	}
}

var (
	taskLabel = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9._ /:·@（），、-]{1,280}$`)
	layerID   = regexp.MustCompile(`^[a-f0-9]{12}$`)
)

func (p *taskProgress) setStage(stage string, finish bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finished || !taskLabel.MatchString(stage) || strings.Contains(stage, "://") {
		return
	}
	p.finished = finish
	if !finish {
		p.resetLayers()
	}
	p.recordStage(stage)
}

func (p *taskProgress) resetLayers() {
	clear(p.layers)
	p.view.Layers = nil
	p.transferring = false
}

func (p *taskProgress) recordStage(stage string) {
	if p.view.Stage != stage {
		p.log(stage)
	}
	p.view.Stage = stage
	p.view.Updated = time.Now().Unix()
}

func (p *taskProgress) log(message string) {
	if len(p.view.Logs) == maxTaskLogs {
		p.view.Logs = p.view.Logs[1:]
	}
	p.view.Logs = append(p.view.Logs, time.Now().Format("15:04:05")+"  "+message)
}

func (p *taskProgress) transfer(v engine.TransferProgress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finished {
		return
	}
	switch v.Stage {
	case "connecting":
		p.resetLayers()
		p.recordStage("连接镜像仓库")
	case "signatures":
		p.resetLayers()
		p.recordStage("读取镜像签名")
	case "config":
		p.transferring = false
		p.recordStage("复制镜像配置")
	case "manifest":
		p.transferring = false
		p.recordStage("写入镜像清单")
	case "retry":
		p.resetLayers()
		p.recordStage("传输失败，正在重试")
	case "layers":
		if layerID.MatchString(v.Layer) && v.Current >= 0 && v.Total >= v.Current && v.Total <= (1<<63-1)/maxTaskLayers {
			p.layer(v)
		}
	}
}

func (p *taskProgress) layer(v engine.TransferProgress) {
	if p.layers == nil {
		p.layers = make(map[string]int)
	}
	index, seen := p.layers[v.Layer]
	if !seen {
		if len(p.layers) >= maxTaskLayers {
			return
		}
		index = len(p.view.Layers)
		p.layers[v.Layer] = index
		p.view.Layers = append(p.view.Layers, layerView{})
	}
	prev := &p.view.Layers[index]
	// A name-only redraw tells us nothing new about a measured layer.
	if prev.Done || (seen && !v.Done && v.Total == 0) {
		return
	}
	p.transferring = true
	p.view.Stage = "处理镜像层"
	p.view.Updated = time.Now().Unix()
	label := "镜像层 " + v.Layer
	if v.Done {
		if v.Cached {
			p.log(label + " 已复用")
		} else {
			// The final "done" line normally has no byte counts.
			v.Total = max(v.Total, prev.Total)
			v.Current = v.Total
			p.log(label + " 已完成")
		}
	} else if !seen {
		p.log("传输" + label)
	}
	*prev = layerView{Layer: v.Layer, Current: v.Current, Total: v.Total, Done: v.Done, Cached: v.Cached}
}
