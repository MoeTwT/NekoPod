package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/MoeTwT/NekoPod/internal/compose"
	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
	"github.com/MoeTwT/NekoPod/internal/registry"
)

type projectRequest struct {
	Targets                     []string
	Writable                    bool
	Filter                      string
	Cursor, Tag, CertificatePEM string
	Login                       *registry.Login
	Registry                    string
	Page                        int
	Spec                        *engine.Request
	KeepOld, KeepCommand        bool
	engine.Request
	Change                 *proxy.Change
	Files                  compose.Files
	Revision, Confirm, Job string
	Pull                   bool
}
type release struct {
	Files  compose.Files
	Images map[string]string
}
type record struct {
	Name, Owner, Revision string
	Draft                 compose.Files
	Active, Previous      *release
}
type summary struct {
	Directory                   string `json:",omitempty"`
	Name, Owner, Revision       string
	Deployed, Changed, Rollback bool
}

func (r record) summary() summary {
	dir := r.Draft.Directory
	if r.Active != nil {
		dir = r.Active.Files.Directory
	}
	return summary{dir, r.Name, r.Owner, r.Revision, r.Active != nil, r.Active == nil || r.Active.Files != r.Draft, r.Previous != nil}
}
func token() string { var b [12]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func readRecord(path string) (record, error) {
	var r record
	b, e := os.ReadFile(path)
	if e != nil {
		return r, e
	}
	if json.Unmarshal(b, &r) != nil || len(r.Owner) != 24 || !compose.Name.MatchString(r.Name) || r.Name+".json" != filepath.Base(path) {
		return r, errors.New("项目记录损坏")
	}
	return r, nil
}
func (r *record) save(path string) error {
	r.Revision = token()
	return saveJSON(path, r)
}
func saveJSON(path string, r any) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(r)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

type job struct {
	Progress                *taskProgress `json:",omitempty"`
	ID, Name, Action, Error string
	Done                    bool
}
type lane struct {
	write sync.Mutex
	mu    sync.Mutex
	jobs  []job
}

var native lane

func (l *lane) find(id string) (job, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, j := range l.jobs {
		if j.ID == id {
			return j, nil
		}
	}
	return job{}, errors.New("任务已过期，请刷新项目状态")
}
func (l *lane) finish(j job, err error) {
	j.Done = true
	if err != nil {
		j.Error = err.Error()
		j.Progress.finish("操作失败")
	} else {
		j.Progress.finish("操作完成")
	}
	engine.Audit(j.Action, j.Name, err == nil)
	l.mu.Lock()
	defer l.mu.Unlock()
	history.finish(j.ID, err != nil, false)
	l.jobs[0] = j
}
func route(ctx context.Context, q projectRequest) (any, error) {
	l := &native
	if strings.HasPrefix(q.Action, "proxy-") {
		return proxyAPI(ctx, q)
	}
	if !strings.HasPrefix(q.Action, "project-") {
		switch q.Action {
		case "task-history":
			return history.list(), nil
		case "registry-ca-list", "registry-ca-preview", "registry-ca-test":
			return registryCA(ctx, q)
		case "registry-accounts":
			return accounts.List()
		case "network-members":
			return networkAPI(ctx, q)
		case "image-ports":
			return engine.ImagePorts(ctx, q.Target)
		case "image-push":
			return transfers.startPush(l, q)
		case "image-pull", "image-pull-retry":
			if q.Action == "image-pull-retry" && (q.Job == "" || q.Image != "" || q.Proxy != "" || q.Target != "") {
				return nil, engine.ErrInvalid
			}
			policy, err := proxies.Read()
			if err != nil {
				return nil, err
			}
			if q.Action == "image-pull-retry" {
				return transfers.retry(l, policy, q.Job, local)
			}
			return transfers.start(l, policy, q.Image, q.Proxy, local)
		case "image-pull-status", "image-transfer-status":
			return transfers.status(), nil
		case "image-pull-cancel", "image-transfer-cancel":
			return transfers.cancelJob(q.Job)
		case "registry-catalog", "registry-private-tags", "registry-manifest":
			if (q.Action == "registry-catalog") != (q.Target == "") || (q.Action == "registry-manifest") != (q.Tag != "") {
				return nil, engine.ErrInvalid
			}
			policy, err := proxies.Read()
			if err != nil {
				return nil, err
			}
			return accounts.Browse(ctx, policy, q.Proxy, registry.PrivateQuery{Host: q.Registry, Repo: q.Target, Last: q.Cursor, Tag: q.Tag})
		case "registry-search", "registry-tags":
			policy, err := proxies.Read()
			if err != nil {
				return nil, err
			}
			return registry.Lookup(ctx, policy, q.Proxy, registry.Query{Registry: q.Registry, Term: q.Target, Page: q.Page, Tags: q.Action == "registry-tags"})
		case "container-details":
			c, e := inspectContainer(ctx, q.Target)
			if e != nil {
				return nil, e
			}
			return c.details(), nil
		case "folder-grant", "folder-revoke":
			return nil, engine.ErrInvalid
		case "folder-list":
			return shares.browse(q.Target, q.Page, q.Filter)
		case "folder-choices":
			return shares.projectChoices()
		case "share-list":
			return shares.list()
		case "activity":
			return engine.Activity(ctx)
		case "status", "logs", "stats":
		default:
			if !l.write.TryLock() {
				return nil, errors.New("当前引擎有任务正在执行")
			}
			defer l.write.Unlock()
		}
		if q.Action == "network-connect" || q.Action == "network-disconnect" || q.Action == "network-rm" {
			result, err := networkAPI(ctx, q)
			engine.Audit(q.Action, q.Target, err == nil)
			return result, err
		}
		if q.Action == "registry-ca-save" || q.Action == "registry-ca-remove" {
			return registryCA(ctx, q)
		}
		if q.Action == "registry-login" || q.Action == "registry-logout" {
			return registryChange(ctx, q)
		}
		if strings.HasPrefix(q.Action, "container-") {
			return editContainer(ctx, q)
		}
		if q.Action == "pull" {
			p, e := proxies.Read()
			if e != nil {
				return nil, e
			}
			image, e := normalizePull(q.Image)
			if e != nil {
				return nil, e
			}
			return pull(ctx, local, p, image, q.Proxy, "")
		}
		return local(ctx, q.Request)
	}
	dir := filepath.Join("data", "projects")
	switch q.Action {
	case "project-import":
		return shares.readCompose(q.Files.Directory, q.Target)
	case "project-stats":
		return engine.ProjectStats(ctx, q.Target)
	case "project-job":
		return l.find(q.Job)
	case "project-list":
		entries, e := os.ReadDir(dir)
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		list := []summary{}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			r, e := readRecord(filepath.Join(dir, entry.Name()))
			if e != nil {
				return nil, e
			}
			list = append(list, r.summary())
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		var last *job
		if len(l.jobs) > 0 {
			j := l.jobs[0]
			last = &j
		}
		return struct {
			Projects []summary
			Last     *job
		}{list, last}, nil
	}
	if !compose.Name.MatchString(q.Target) {
		return nil, errors.New("项目名需以小写字母或数字开头，限 32 位，可含小写字母、数字、下划线和短横线")
	}
	path := filepath.Join(dir, q.Target+".json")
	if q.Action == "project-validate" {
		owner := token()
		if r, err := readRecord(path); err == nil {
			owner = r.Owner
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		p, e := compose.Compile(ctx, q.Target, owner, q.Files)
		if e != nil {
			return nil, e
		}
		s := engine.Snapshot{Limits: engine.DetectLimits()}
		s.Containers, e = engine.Activity(ctx)
		if e != nil {
			return nil, e
		}
		if e = preflight(owner, s, p); e != nil {
			return nil, e
		}
		type preview struct {
			RuntimeProxy                     engine.RuntimeProxy `json:",omitzero"`
			Name, Image, ContainerName, User string
			Depends                          []string
			Ports                            []engine.Binding
			CPUSet                           string
			CPUMilli, PidsLimit, Memory      int
			Mounts                           []string
			Shares                           []engine.ShareMount
		}
		var out []preview
		for _, s := range p.Services {
			v := preview{RuntimeProxy: s.Request.RuntimeProxy, ContainerName: s.Request.Target, User: s.Request.Managed.User, Shares: s.Request.Shares, Name: s.Name, Image: s.Image, Depends: s.Depends, Ports: s.Request.Managed.Ports, CPUSet: s.Request.CPUSet, CPUMilli: s.Request.CPUMilli, PidsLimit: s.Request.PidsLimit, Memory: s.Request.Memory}
			for _, m := range s.Request.Managed.Mounts {
				v.Mounts = append(v.Mounts, m.Path)
			}
			out = append(out, v)
		}
		return out, nil
	}
	if q.Action == "project-get" {
		r, e := readRecord(path)
		if e != nil {
			return nil, e
		}
		return r, nil
	}
	if !l.write.TryLock() {
		return nil, errors.New("当前引擎有任务正在执行，请稍后重试")
	}
	async := false
	defer func() {
		if !async {
			l.write.Unlock()
		}
	}()
	r, e := readRecord(path)
	if os.IsNotExist(e) && q.Action == "project-save" && q.Revision == "" {
		r = record{Name: q.Target, Owner: token()}
	} else if e != nil {
		return nil, errors.New("无法打开项目，请刷新列表")
	}
	if q.Revision != r.Revision {
		return nil, errors.New("项目已被修改，请先导出本地改动，再重新打开")
	}
	switch q.Action {
	case "project-export":
		if q.Confirm == "" || q.Confirm != r.Draft.Directory {
			return nil, engine.ErrInvalid
		}
		e = shares.exportDraft(r.Draft)
		engine.Audit(q.Action, r.Name, e == nil)
		return e == nil, e
	case "project-save":
		if q.Files.Directory != "" {
			if _, e = shares.projectAccess(q.Files.Directory, false); e != nil {
				return nil, e
			}
		}
		if e = q.Files.CheckSize(); e != nil {
			return nil, e
		}
		r.Draft = q.Files
		if e = r.save(path); e != nil {
			return nil, e
		}
		engine.Audit(q.Action, r.Name, true)
		return r.summary(), nil
	case "project-delete", "project-purge", "project-down":
		if q.Confirm != r.Name {
			return nil, errors.New("请输入项目名确认")
		}
	case "project-start", "project-stop", "project-restart", "project-deploy", "project-rollback":
	default:
		return nil, engine.ErrInvalid
	}
	var policy proxy.Policy
	if q.Action == "project-deploy" {
		policy, e = proxies.Read()
		if e != nil {
			return nil, e
		}
		if _, e = policy.Route(q.Proxy, "registry.invalid/example", q.Target); e != nil {
			return nil, e
		}
	}
	// The job outlives its CGI connection. Hand off a separate lifecycle read
	// lock so package shutdown cannot interrupt the middle of a replacement.
	if !lifecycleMu.TryRLock() {
		return nil, errors.New("套件正在切换状态")
	}
	j := job{Progress: newTaskProgress("检查项目状态"), ID: token(), Name: r.Name, Action: q.Action}
	l.mu.Lock()
	history.add(j.ID, j.Action, j.Name, "running", j.Progress)
	l.jobs = append([]job{j}, l.jobs[:min(15, len(l.jobs))]...)
	l.mu.Unlock()
	async = true
	go func() {
		defer lifecycleMu.RUnlock()
		defer l.write.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		op := operation{ctx: j.Progress.attach(ctx), path: path, r: r, run: local, policy: policy}
		l.finish(j, op.execute(q))
	}()
	return j, nil
}

type operation struct {
	policy proxy.Policy
	ctx    context.Context
	path   string
	r      record
	run    func(context.Context, engine.Request) (any, error)
}

func (o *operation) request(q engine.Request) (any, error) {
	return o.run(o.ctx, q)
}
func (o *operation) snapshot() (engine.Snapshot, error) {
	v, e := o.request(engine.Request{Action: "status"})
	var s engine.Snapshot
	if e != nil {
		return s, e
	}
	s, ok := v.(engine.Snapshot)
	if !ok {
		return s, errors.New("读取原生引擎状态失败")
	}
	return s, nil
}
func (o *operation) action(a, target string) error {
	_, e := o.request(engine.Request{Action: a, Target: target})
	return e
}

func (o *operation) execute(q projectRequest) error {
	r := &o.r
	s, e := o.snapshot()
	if e != nil {
		return e
	}
	var old compose.Plan
	if r.Active != nil {
		old, e = compose.Compile(o.ctx, r.Name, r.Owner, r.Active.Files)
		if e != nil {
			return e
		}
	}
	switch q.Action {
	case "project-start", "project-stop", "project-restart":
		if r.Active == nil {
			return errors.New("请先部署项目")
		}
		return o.control(s, old, strings.TrimPrefix(q.Action, "project-"))
	case "project-down", "project-delete", "project-purge":
		if e = o.control(s, old, "down"); e != nil {
			return e
		}
		for _, n := range s.Networks {
			if n.Owner == r.Owner {
				if e = o.action("network-rm", n.Name); e != nil {
					return e
				}
			}
		}
		if q.Action == "project-down" {
			r.Active = nil
			r.Previous = nil
			return r.save(o.path)
		}
		if q.Action == "project-purge" {
			for _, v := range s.Volumes {
				if v.Owner == r.Owner {
					if e = o.action("volume-rm", v.Name); e != nil {
						return e
					}
				}
			}
		}
		return os.Remove(o.path)
	}
	next := &release{Files: r.Draft, Images: map[string]string{}}
	if q.Action == "project-rollback" {
		if r.Previous == nil {
			return errors.New("没有可回退的版本")
		}
		next = r.Previous
	}
	step(o.ctx, "校验项目配置")
	plan, e := compose.Compile(o.ctx, r.Name, r.Owner, next.Files)
	if e != nil {
		return e
	}
	if e = o.prepare(s, plan, next, q); e != nil {
		return e
	}
	if e = o.resources(s, plan); e != nil {
		return e
	}
	if e = o.control(s, old, "down"); e == nil {
		e = o.launch(plan, next, nil)
	}
	if e == nil {
		updated := *r
		updated.Previous = r.Active
		updated.Active = next
		if q.Action == "project-rollback" {
			updated.Draft = next.Files
		}
		e = updated.save(o.path)
	}
	if e != nil {
		if recovery := o.recover(s, old, plan); recovery != nil {
			return fmt.Errorf("%w；恢复未完成，请检查项目资源: %v", e, recovery)
		}
		if r.Active == nil {
			return fmt.Errorf("%w；已清理本次容器，保留项目卷", e)
		}
		return fmt.Errorf("%w；已恢复原部署", e)
	}
	return nil
}
