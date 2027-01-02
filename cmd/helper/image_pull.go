package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

// The engine already serializes writes. Only the latest image transfer is
// retained, separately from Compose jobs. No proxy or stderr is exposed.
type imageTransfer struct {
	ID, Image, Error string
	Push             bool
	Digest           string `json:",omitempty"`
	Done, Canceled   bool
}
type transferTracker struct {
	mu      sync.Mutex
	current imageTransfer
	cancel  context.CancelFunc
	done    chan struct{}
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

func (t *transferTracker) start(l *lane, policy proxy.Policy, image, choice string, run func(context.Context, engine.Request) (any, error)) (imageTransfer, error) {
	if _, e := (engine.Request{Action: "pull", Image: image}).Args(); e != nil {
		return imageTransfer{}, errors.New("请填写包含仓库域名的完整镜像地址")
	}
	if _, e := policy.Route(choice, image, ""); e != nil {
		return imageTransfer{}, e
	}
	if !l.write.TryLock() {
		return imageTransfer{}, errors.New("当前引擎有任务正在执行，请稍后重试")
	}
	return t.launch(l, imageTransfer{Image: image}, func(ctx context.Context) (string, error) {
		_, e := pull(ctx, run, policy, image, choice, "")
		return "", e
	}), nil
}

// launch takes ownership of the lane's write lock until the worker exits.
func (t *transferTracker) launch(l *lane, j imageTransfer, work func(context.Context) (string, error)) imageTransfer {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	j.ID = token()
	done := make(chan struct{})
	t.mu.Lock()
	t.current, t.cancel, t.done = j, cancel, done
	t.mu.Unlock()
	go func(job imageTransfer) {
		defer close(done)
		defer l.write.Unlock()
		defer cancel()
		digest, e := work(ctx)
		job.Digest = digest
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
			case errors.Is(ctx.Err(), context.DeadlineExceeded):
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
		t.mu.Lock()
		t.current = job
		t.cancel = nil
		t.mu.Unlock()
	}(j)
	return j
}
