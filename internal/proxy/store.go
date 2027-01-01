// Package proxy owns the private pull policy. Only View leaves the helper.
package proxy

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeTwT/NekoPod/internal/engine"
)

type Profile struct {
	Name, Endpoint, Backup       string
	Default, Authenticated       bool
	Timeout                      int
	Registries, Projects, Bypass []string
}
type Change struct {
	Profile            Profile
	Username, Password string
	Forget, Create     bool
}
type View struct {
	Revision string
	Profiles []Profile
}
type account struct{ Username, Password string }
type Policy struct {
	View
	Accounts map[string]account
}
type Store struct {
	Dir string
	mu  sync.Mutex
}

var errUnreadable = errors.New("无法解密代理配置，请检查配置文件和本机密钥。已停止自动连接")
var profileName = regexp.MustCompile(`^[a-zA-Z0-9\p{Han}][a-zA-Z0-9_ .\p{Han}-]{0,39}$`)
var projectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
var registryName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?$`)
var format = []byte("NekoPod-pull-policy-v1")

// Match the host portion accepted by the pull command, including an explicit port.
func validRegistry(r string) bool {
	if len(r) > 253 || !registryName.MatchString(r) || !strings.ContainsAny(r, ".:") {
		return false
	}
	host, port, hasPort := strings.Cut(r, ":")
	if strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return false
	}
	if !hasPort {
		return true
	}
	n, e := strconv.ParseUint(port, 10, 16)
	return e == nil && n > 0
}

func (s *Store) key(create bool) (cipher.AEAD, error) {
	path := filepath.Join(s.Dir, "pull.key")
	key, e := os.ReadFile(path)
	if os.IsNotExist(e) && create {
		key = make([]byte, 32)
		rand.Read(key)
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, e
		}
		_, e = f.Write(key)
		if e == nil {
			e = f.Sync()
		}
		f.Close()
		if e != nil {
			return nil, e
		}
	} else if e != nil || len(key) != 32 {
		return nil, errUnreadable
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (s *Store) read() (Policy, error) {
	var p Policy
	b, e := os.ReadFile(filepath.Join(s.Dir, "pull.enc"))
	if os.IsNotExist(e) {
		if _, k := os.Stat(filepath.Join(s.Dir, "pull.key")); !os.IsNotExist(k) {
			return p, errUnreadable
		}
		return Policy{View: View{Profiles: []Profile{}}, Accounts: map[string]account{}}, nil
	}
	if e != nil {
		return p, errUnreadable
	}
	a, e := s.key(false)
	if e != nil {
		return p, errUnreadable
	}
	raw, e := a.Open(nil, nil, b, format)
	if e != nil || json.Unmarshal(raw, &p) != nil || p.Accounts == nil || p.Revision == "" || p.validate() != nil {
		return Policy{}, errUnreadable
	}
	return p, nil
}
func (s *Store) Read() (Policy, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.read() }

func (s *Store) write(p Policy) error {
	if e := os.MkdirAll(s.Dir, 0700); e != nil {
		return e
	}
	raw, e := json.Marshal(p)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(s.Dir, ".pull-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	a, e := s.key(true)
	if e != nil {
		f.Close()
		return e
	}
	_, e = f.Write(a.Seal(nil, nil, raw, format))
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(s.Dir, "pull.enc"))
}

func (p Policy) index(name string) int {
	return slices.IndexFunc(p.Profiles, func(v Profile) bool { return v.Name == name })
}
func (p Policy) validate() error {
	if len(p.Profiles) > 32 {
		return errors.New("最多保存 32 个代理")
	}
	sites, projects := map[string]bool{}, map[string]bool{}
	for _, v := range p.Profiles {
		if v.Name == "direct" || !profileName.MatchString(v.Name) || strings.TrimSpace(v.Name) != v.Name {
			return errors.New("代理名称需为 1–40 位中文、字母或数字，可含空格、点、短横线或下划线")
		}
		u, e := url.Parse(v.Endpoint)
		if e != nil || u.User != nil || u.ForceQuery || strings.ContainsAny(v.Endpoint, "?#") || u.Scheme == "" {
			return errors.New("代理地址不能包含凭据、参数或片段")
		}
		if env, e := engine.ProxyEnv(p.address(v)); e != nil || len(env) == 0 {
			return errors.New("请输入含协议、主机和端口的有效代理地址")
		}
		if v.Timeout < 5 || v.Timeout > 45 {
			return errors.New("每次尝试的超时需为 5–45 秒")
		}
		if v.Backup != "" && (v.Backup == v.Name || p.index(v.Backup) < 0) {
			return errors.New("备用代理无效或仍被其他配置引用")
		}
		if len(v.Registries)+len(v.Projects)+len(v.Bypass) > 128 {
			return errors.New("每个代理最多配置 128 条规则")
		}
		for _, r := range v.Registries {
			if !validRegistry(r) || sites[r] || slices.Contains(v.Bypass, r) {
				return errors.New("仓库地址无效、重复或与绕过规则冲突")
			}
			sites[r] = true
		}
		for _, r := range v.Bypass {
			if !validRegistry(r) {
				return errors.New("绕过规则需要完整仓库主机名，可含端口")
			}
		}
		for _, n := range v.Projects {
			if !projectName.MatchString(n) || projects[n] {
				return errors.New("项目名无效或已分配其他代理")
			}
			projects[n] = true
		}
	}
	return nil
}
func (s *Store) Update(revision string, c Change, remove bool) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := s.read()
	if e != nil {
		return View{}, e
	}
	if p.Revision != revision {
		return View{}, errors.New("代理配置已变化，请刷新后重试")
	}
	v := c.Profile
	i := p.index(v.Name)
	if remove {
		if i < 0 {
			return View{}, errors.New("代理不存在")
		}
		p.Profiles = slices.Delete(p.Profiles, i, i+1)
		delete(p.Accounts, v.Name)
	} else {
		if c.Create != (i < 0) {
			return View{}, errors.New("代理已存在或已删除，请刷新列表")
		}
		if (c.Username == "") != (c.Password == "") || len(c.Username) > 255 || len(c.Password) > 512 || strings.ContainsAny(c.Username, ":\r\n\x00") || strings.ContainsAny(c.Password, "\r\n\x00") {
			return View{}, errors.New("请同时填写有效的用户名和密码")
		}
		if c.Forget {
			delete(p.Accounts, v.Name)
		} else if c.Username != "" {
			p.Accounts[v.Name] = account{c.Username, c.Password}
		} else if i >= 0 && v.Endpoint != p.Profiles[i].Endpoint && p.Profiles[i].Authenticated {
			return View{}, errors.New("更换代理地址时需重新输入凭据或清除认证")
		}
		_, v.Authenticated = p.Accounts[v.Name]
		if v.Default {
			for k := range p.Profiles {
				p.Profiles[k].Default = false
			}
		}
		if i < 0 {
			p.Profiles = append(p.Profiles, v)
		} else {
			p.Profiles[i] = v
		}
	}
	if e := p.validate(); e != nil {
		return View{}, e
	}
	var b [12]byte
	rand.Read(b[:])
	p.Revision = hex.EncodeToString(b[:])
	if e = s.write(p); e != nil {
		return View{}, e
	}
	return p.View, nil
}
