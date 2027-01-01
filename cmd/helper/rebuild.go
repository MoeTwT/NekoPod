package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type podmanCall func(context.Context, ...string) (string, error)

func runPodman(ctx context.Context, args ...string) (string, error) {
	return engine.Run(ctx, nil, args...)
}

type rebuildResult struct{ ID, Backup, Warning string }

func (c containerSource) rebuild(ctx context.Context, s engine.Request, keep bool, run podmanCall) (rebuildResult, error) {
	var result rebuildResult
	args, e := s.Args()
	if e != nil {
		return result, e
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	// A disconnected browser must not abort the swap halfway through.
	op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 50*time.Second)
	defer cancel()
	running := c.State == "running"
	backup := "np-backup-" + token()
	renamed := false
	var replacement string
	// Clean up by verified ID only. Never remove volumes, even on rollback.
	restore := func(reason string) (rebuildResult, error) {
		recovery, done := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer done()
		attempt := func(a ...string) bool { _, err := run(recovery, a...); return err == nil }
		failed := func() (rebuildResult, error) {
			return rebuildResult{}, fmt.Errorf("%s，未能完整恢复。请刷新并检查原容器 %s 和备用名称 %s，勿删除原容器", reason, c.ID[:12], backup)
		}
		if replacement != "" && !attempt("rm", "-f", replacement) {
			return failed()
		}
		if renamed && !attempt("rename", c.ID, c.spec.Target) {
			return failed()
		}
		if running {
			if !attempt("start", c.ID) {
				return failed()
			}
			status, err := run(recovery, "container", "inspect", "--format", "{{.State.Status}}", c.ID)
			if err != nil || status != "running" {
				return failed()
			}
		}
		return rebuildResult{}, errors.New(reason + "，已恢复原容器，请重新打开编辑器")
	}
	if running {
		if _, e = run(op, "stop", c.ID); e != nil {
			return restore("停止原容器失败")
		}
	}
	if _, e = run(op, "rename", c.ID, backup); e != nil {
		return restore("保留原容器失败")
	}
	renamed = true
	id, e := run(op, append([]string{"create"}, args[2:]...)...)
	if e != nil || !ownerID.MatchString(id) || id == c.ID {
		return restore("新容器创建失败")
	}
	replacement = id
	if running {
		if _, e = run(op, "start", id); e != nil {
			return restore("新容器启动失败")
		}
		select {
		case <-op.Done():
			return restore("启动检查超时")
		case <-time.After(time.Second):
		}
		state, e := run(op, "container", "inspect", "--format", "{{.State.Status}}", id)
		if e != nil || state != "running" {
			return restore("新容器未持续运行")
		}
	}
	result.ID = id
	if !keep {
		if _, e = run(op, "rm", c.ID); e == nil {
			return result, nil
		}
		result.Warning = "原容器未能移除，请检查"
	}
	result.Backup = backup
	return result, nil
}
