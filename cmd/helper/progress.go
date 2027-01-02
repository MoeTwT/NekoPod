package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

const maxTaskLogs = 64

type progressView struct {
	Stage, Unit      string
	Logs             []string
	Current, Total   int64
	Started, Updated int64
}

type taskProgress struct {
	mu       sync.Mutex
	view     progressView
	finished bool
	active   string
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
	return json.Marshal(p.view)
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

// phase and log run with the task lock held. Keep the UI's byte counter
// strictly scoped to one layer and clear it on every transition.
func (p *taskProgress) phase(stage string) {
	clear(p.layers)
	p.active, p.view.Unit, p.view.Current, p.view.Total = "", "", 0, 0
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
		if layerID.MatchString(v.Layer) && v.Current >= 0 && v.Total >= v.Current {
			p.layer(v)
		}
	}
}

func (p *taskProgress) layer(v engine.TransferProgress) {
	if p.layers == nil {
		p.layers = make(map[string]engine.TransferProgress)
	}
	prev, seen := p.layers[v.Layer]
	if prev.Done || (!seen && len(p.layers) >= 256) {
		return
	}
	p.layers[v.Layer] = v
	p.view.Updated = time.Now().Unix()
	label := "镜像层 " + v.Layer
	if v.Done {
		if v.Cached {
			p.log(label + " 已复用")
		} else {
			p.log(label + " 已完成")
		}
		if p.active != "" && p.active != v.Layer {
			return
		}
		// A second layer may be stalled, with no new frames arriving.
		// Display its last real measurement rather than losing the sample.
		p.active, p.view.Unit, p.view.Current, p.view.Total = "", "", 0, 0
		p.view.Stage = "处理镜像层"
		v = engine.TransferProgress{}
		for _, other := range p.layers {
			if !other.Done && other.Total > v.Total {
				v = other
			}
		}
		if v.Total == 0 {
			return
		}
	} else if !seen {
		p.log("传输" + label)
	}
	// Podman redraws parallel layers together. Keep the same measured layer
	// selected until it finishes instead of jumping between percentages.
	if p.active == "" || p.active == v.Layer {
		p.view.Stage = "传输镜像层 " + v.Layer
		if v.Total > 0 {
			p.active, p.view.Unit = v.Layer, "bytes"
			p.view.Current, p.view.Total = v.Current, v.Total
		}
	}
}
