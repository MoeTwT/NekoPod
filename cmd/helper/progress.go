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
	MeasuredLayers   int `json:",omitempty"`
}

type taskProgress struct {
	mu       sync.Mutex
	view     progressView
	finished bool
	layers   map[string]engine.TransferProgress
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
	var active string
	for _, layer := range p.layers {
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
	p.phase(stage)
}

// phase and log run with the task lock held. A retry, another image or
// a different step invalidates all previously observed layers.
func (p *taskProgress) phase(stage string) {
	clear(p.layers)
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
		p.phase("连接镜像仓库")
	case "signatures":
		p.phase("读取镜像签名")
	case "config":
		p.phase("复制镜像配置")
	case "manifest":
		p.phase("写入镜像清单")
	case "retry":
		p.phase("传输失败，正在重试")
	case "layers":
		if layerID.MatchString(v.Layer) && v.Current >= 0 && v.Total >= v.Current && v.Total <= (1<<63-1)/maxTaskLayers {
			p.layer(v)
		}
	}
}

func (p *taskProgress) layer(v engine.TransferProgress) {
	if p.layers == nil {
		p.layers = make(map[string]engine.TransferProgress)
	}
	prev, seen := p.layers[v.Layer]
	if prev.Done || (!seen && len(p.layers) >= maxTaskLayers) {
		return
	}
	// A name-only redraw tells us nothing new about a measured layer.
	if seen && !v.Done && v.Total == 0 {
		return
	}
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
	p.layers[v.Layer] = v
}
