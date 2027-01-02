package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
	"github.com/distribution/reference"
)

// The engine already serializes writes. Only the latest image transfer is
// retained, separately from Compose jobs. No proxy or stderr is exposed.
type imageTransfer struct {
	ID, Image, Error string
	ImageID          string        `json:",omitempty"`
	Progress         *taskProgress `json:",omitempty"`
	Push             bool
	Digest           string `json:",omitempty"`
	Done, Canceled   bool
}
type transferTracker struct {
	mu      sync.Mutex
	current imageTransfer
	cancel  context.CancelFunc
	done    chan struct{}
	// Only the last unsuccessful pull may be replayed. Keep the original
	// selector out of status, history, and persistent storage.
	retryChoice string
	expiry      *time.Timer
}

var transfers transferTracker

func (t *transferTracker) status() imageTransfer {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.current
}

func (t *transferTracker) cancelJob(id string) (imageTransfer, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if id == "" || id != t.current.ID {
		return imageTransfer{}, errors.New("镜像传输任务已变化，请刷新")
	}
	if t.cancel != nil {
		t.cancel()
	}
	return t.current, nil
}

// Called with the exclusive lifecycle lock. No new transfers can begin here.
func (t *transferTracker) shutdown() {
	t.mu.Lock()
	if t.cancel != nil {
		t.cancel()
	}
	done := t.done
	t.mu.Unlock()
	if done != nil {
		<-done
	}
}

func normalizePull(image string) (string, error) {
	image = strings.TrimSpace(image)
	if len(image) <= 256 {
		if ref, err := reference.ParseNormalizedNamed(image); err == nil {
			full := reference.TagNameOnly(ref).String()
			if _, err = (engine.Request{Action: "pull", Image: full}).Args(); err == nil {
				return full, nil
			}
		}
	}
	return "", errors.New("镜像地址无效，例如 nginx:alpine 或 deluan/navidrome:latest")
}

func (t *transferTracker) start(l *lane, policy proxy.Policy, image, choice string, run func(context.Context, engine.Request) (any, error)) (imageTransfer, error) {
	image, err := normalizePull(image)
	if err != nil {
		return imageTransfer{}, err
	}
	if !l.write.TryLock() {
		return imageTransfer{}, errors.New("当前引擎有任务正在执行，请稍后重试")
	}
	return t.beginPull(l, policy, image, choice, run)
}

// Check the task after acquiring the writer, so two tabs cannot both replay
// the same failure or change the destination of a temporary connection.
func (t *transferTracker) retry(l *lane, policy proxy.Policy, id string, run func(context.Context, engine.Request) (any, error)) (imageTransfer, error) {
	if !l.write.TryLock() {
		return imageTransfer{}, errors.New("当前引擎有任务正在执行，请稍后重试")
	}
	t.mu.Lock()
	prev, choice := t.current, t.retryChoice
	t.mu.Unlock()
	if id == "" || prev.ID != id || !prev.Done || prev.Push || (!prev.Canceled && prev.Error == "") {
		l.write.Unlock()
		return imageTransfer{}, errors.New("拉取任务已变化，请刷新镜像列表")
	}
	if choice == "@" {
		l.write.Unlock()
		return imageTransfer{}, errors.New("临时代理已过期，请从「拉取镜像」重新填写")
	}
	return t.beginPull(l, policy, prev.Image, choice, run)
}

// Caller holds l.write. Resolve saved profiles again; never retain a copy
// of the account or fall back to a different connection if it was removed.
func (t *transferTracker) beginPull(l *lane, policy proxy.Policy, image, choice string, run func(context.Context, engine.Request) (any, error)) (imageTransfer, error) {
	if _, e := policy.Route(choice, image, ""); e != nil {
		l.write.Unlock()
		return imageTransfer{}, e
	}
	return t.launch(l, imageTransfer{Image: image}, choice, func(ctx context.Context) (string, error) {
		v, e := pull(ctx, run, policy, image, choice, "")
		id, _ := v.(string)
		return strings.TrimPrefix(id, "sha256:"), e
	}), nil
}

// launch takes ownership of the lane's write lock until the worker exits.
func (t *transferTracker) launch(l *lane, j imageTransfer, choice string, work func(context.Context) (string, error)) imageTransfer {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	j.ID = token()
	j.Progress = newTaskProgress("准备连接仓库")
	action := "image-pull"
	if j.Push {
		action = "image-push"
	}
	history.add(j.ID, action, j.Image, "running", j.Progress)
	done := make(chan struct{})
	t.mu.Lock()
	if t.expiry != nil {
		t.expiry.Stop()
		t.expiry = nil
	}
	t.retryChoice = ""
	t.current, t.cancel, t.done = j, cancel, done
	t.mu.Unlock()
	go func(job imageTransfer) {
		defer close(done)
		defer l.write.Unlock()
		defer cancel()
		digest, e := work(job.Progress.attach(ctx))
		if job.Push {
			job.Digest = digest
		} else if e == nil && engine.ValidImageID(digest) {
			job.ImageID = digest
		}
		job.Done = true
		if e != nil {
			switch {
			case errors.Is(ctx.Err(), context.Canceled):
				job.Canceled = true
			case job.Push && errors.Is(e, context.DeadlineExceeded):
				job.Error = "推送超时，请先核对远端标签"
			case job.Push:
				job.Error = engine.ErrPushFailed.Error()
				if errors.Is(e, engine.ErrAuthFile) || errors.Is(e, engine.ErrPushDigest) {
					job.Error = e.Error()
				}
			case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(e, context.DeadlineExceeded):
				job.Error = "拉取超时，请检查网络后重试"
			case errors.Is(e, engine.ErrRegistryAuth), errors.Is(e, engine.ErrAuthFile):
				job.Error = e.Error()
			case strings.Contains(e.Error(), "manifest unknown"):
				job.Error = "没有找到此标签或摘要"
			case strings.Contains(e.Error(), "no image found in manifest list"):
				job.Error = "镜像没有与本机匹配的平台"
			case strings.Contains(e.Error(), "no space left on device"):
				job.Error = "存储空间不足"
			case strings.Contains(e.Error(), "toomanyrequests"):
				job.Error = "拉取次数已达上限，请稍后重试"
			default:
				job.Error = "拉取失败，请检查镜像地址、访问权限、代理或超时设置"
			}
		}
		switch {
		case job.Canceled:
			job.Progress.finish("已取消")
		case job.Error != "":
			job.Progress.finish("传输失败")
		case job.Push:
			job.Progress.finish("推送完成")
		default:
			job.Progress.finish("拉取完成")
		}
		t.mu.Lock()
		history.finish(job.ID, job.Error != "", job.Canceled)
		t.current = job
		if !job.Push && (job.Error != "" || job.Canceled) {
			t.retryChoice = choice
			if choice != "" && !strings.HasPrefix(choice, "@") {
				id := job.ID
				t.expiry = time.AfterFunc(20*time.Minute, func() { t.expireTemporary(id) })
			}
		}
		t.cancel = nil
		t.mu.Unlock()
	}(j)
	return j
}

func (t *transferTracker) expireTemporary(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.current.ID == id && t.expiry != nil {
		t.retryChoice = "@"
		t.expiry = nil
	}
}
