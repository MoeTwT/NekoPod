package registry

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeTwT/NekoPod/internal/secretfile"
)

// Login is write-only at the API boundary. Never return it in a response.
type Login struct{ Username, Password string }
type Accounts struct {
	Dir string
	mu  sync.Mutex
}
type View struct {
	Revision string
	Hosts    []string
}
type records struct {
	Revision string
	Logins   map[string]Login
}

var label = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var unreadable = errors.New("无法读取仓库凭据，请检查密钥和加密文件")
var stale = errors.New("仓库登录信息已变化，请刷新后重试")

func ValidHost(site string) bool {
	if len(site) > 253 || !strings.ContainsAny(site, ".:") {
		return false
	}
	host, port, hasPort := strings.Cut(site, ":")
	if hasPort {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 || port[0] == '0' {
			return false
		}
	}
	for _, part := range strings.Split(host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	if strings.Trim(host, "0123456789.") == "" {
		ip, e := netip.ParseAddr(host)
		return e == nil && ip.Is4()
	}
	return true
}
func (l Login) Valid() bool {
	return l.Username != "" && strings.TrimSpace(l.Username) == l.Username && len(l.Username) <= 256 && !strings.ContainsAny(l.Username, ":\r\n\x00") && l.Password != "" && len(l.Password) <= 16384 && !strings.ContainsAny(l.Password, "\r\n\x00")
}
func (s *Accounts) file() secretfile.File {
	return secretfile.File{Dir: s.Dir, Name: "accounts", Domain: "NekoPod-registry-accounts-v1"}
}
func (s *Accounts) read() (records, error) {
	var r records
	ok, e := s.file().Read(&r)
	if e != nil {
		return records{}, unreadable
	}
	if !ok {
		return records{Logins: map[string]Login{}}, nil
	}
	if r.Revision == "" || r.Logins == nil || len(r.Logins) > 32 {
		return records{}, unreadable
	}
	for site, l := range r.Logins {
		if !ValidHost(site) || !l.Valid() {
			return records{}, unreadable
		}
	}
	return r, nil
}
func (r records) view() View {
	if len(r.Logins) == 0 {
		return View{Revision: r.Revision, Hosts: []string{}}
	}
	return View{Revision: r.Revision, Hosts: slices.Sorted(maps.Keys(r.Logins))}
}
func (s *Accounts) List() (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.read()
	return r.view(), e
}
func (s *Accounts) ForImage(image string) (*Login, error) {
	host, _, found := strings.Cut(image, "/")
	if !found {
		return nil, errors.New("镜像仓库地址无效")
	}
	return s.forHost(host)
}
func (s *Accounts) forHost(host string) (*Login, error) {
	if !ValidHost(host) {
		return nil, errors.New("镜像仓库地址无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.read()
	if e != nil {
		return nil, e
	}
	l, ok := r.Logins[host]
	if !ok {
		return nil, nil
	}
	return &l, nil
}
func (s *Accounts) Update(rev, host string, login *Login) (View, error) {
	if !ValidHost(host) || (login != nil && !login.Valid()) {
		return View{}, errors.New("仓库地址或凭据格式无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.read()
	if e != nil {
		return View{}, e
	}
	if rev != r.Revision {
		return View{}, stale
	}
	if login == nil {
		if _, ok := r.Logins[host]; !ok {
			return View{}, stale
		}
		delete(r.Logins, host)
	} else {
		r.Logins[host] = *login
		if len(r.Logins) > 32 {
			return View{}, errors.New("最多保存 32 个仓库登录")
		}
	}
	var id [12]byte
	rand.Read(id[:])
	r.Revision = hex.EncodeToString(id[:])
	if s.file().Write(r) != nil {
		return View{}, errors.New("无法保存仓库登录信息")
	}
	return r.view(), nil
}
