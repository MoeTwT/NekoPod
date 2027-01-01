package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MoeTwT/NekoPod/internal/engine"
	"github.com/MoeTwT/NekoPod/internal/proxy"
)

const maxCABytes = 64 << 10
const maxCASites = 32

type Certificate struct {
	Subject, Issuer, Fingerprint string
	NotBefore, NotAfter          time.Time
}
type CAView struct {
	Host, Revision string
	Certificates   []Certificate
}

// Only the metadata above crosses the API boundary. The directory is derived
// from a validated registry authority, never a filename supplied by the user.
type siteCA struct {
	CAView
	dir   string
	raw   []byte
	certs []*x509.Certificate
}

var invalidCA = errors.New("仅接受 PEM 格式的 CA 公共证书，请移除私钥、服务器证书及其他内容")
var caStorage = errors.New("无法读取或保存仓库 CA，请检查证书目录和文件权限")
var caStale = errors.New("仓库 CA 已变化，请刷新列表后重试")
var wrongCA = errors.New("证书验证失败，请核对仓库地址、证书链、有效期和 NAS 时间")

func parseCA(host string, raw []byte, now time.Time) (*siteCA, error) {
	if !ValidHost(host) {
		return nil, errors.New("请填写仓库域名或主机名和端口，不含协议或路径")
	}
	if len(raw) > maxCABytes {
		return nil, errors.New("证书文件不能超过 64 KiB")
	}
	ca := &siteCA{CAView: CAView{Host: host}}
	const begin = "-----BEGIN CERTIFICATE-----"
	const end = "-----END CERTIFICATE-----"
	for rest := bytes.TrimSpace(raw); len(rest) > 0; rest = bytes.TrimSpace(rest) {
		if len(ca.certs) >= 8 {
			return nil, errors.New("每个仓库最多导入 8 张 CA 证书")
		}
		// pem.Decode can silently skip invalid or non-PEM text. Decode exactly
		// one block at a time and reject all unconsumed data.
		i := bytes.Index(rest, []byte(end))
		if i < 0 || !bytes.HasPrefix(rest, []byte(begin)) || bytes.Count(rest[:i], []byte("-----BEGIN")) != 1 {
			return nil, invalidCA
		}
		i += len(end)
		block, tail := pem.Decode(rest[:i])
		if block == nil || len(tail) != 0 || block.Type != "CERTIFICATE" || len(block.Headers) > 0 {
			return nil, invalidCA
		}
		rest = rest[i:]
		cert, e := x509.ParseCertificate(block.Bytes)
		if e != nil || !cert.BasicConstraintsValid || !cert.IsCA || cert.KeyUsage != 0 && cert.KeyUsage&x509.KeyUsageCertSign == 0 {
			return nil, invalidCA
		}
		if !now.IsZero() && (now.Before(cert.NotBefore) || now.After(cert.NotAfter)) {
			return nil, errors.New("CA 证书未生效或已过期，请检查证书有效期和 NAS 时间")
		}
		fp := fmt.Sprintf("%x", sha256.Sum256(cert.Raw))
		for _, c := range ca.Certificates {
			if c.Fingerprint == fp {
				return nil, errors.New("证书重复，请移除重复的证书")
			}
		}
		ca.Certificates = append(ca.Certificates, Certificate{cert.Subject.String(), cert.Issuer.String(), fp, cert.NotBefore, cert.NotAfter})
		ca.certs = append(ca.certs, cert)
		ca.raw = append(ca.raw, pem.EncodeToMemory(block)...)
	}
	if len(ca.certs) == 0 || len(ca.raw) > maxCABytes {
		return nil, invalidCA
	}
	ca.Revision = fmt.Sprintf("%x", sha256.Sum256(append([]byte(host+"\n"), ca.raw...)))
	return ca, nil
}

func PreviewCA(host, contents string) (CAView, error) {
	ca, e := parseCA(host, []byte(contents), time.Now())
	if e != nil {
		return CAView{}, e
	}
	return ca.CAView, nil
}

func (s *Accounts) caRoot() string { return filepath.Join(s.Dir, "ca") }

// The parent is part of the helper's private data directory. Reject symlinks
// before handing the directory to Podman, which scans all .crt/.cert/.key files.
func (s *Accounts) checkCADirs() error {
	for _, dir := range []string{s.Dir, s.caRoot()} {
		st, e := os.Lstat(dir)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil || !st.IsDir() {
			return caStorage
		}
	}
	return nil
}

func (s *Accounts) caFor(host string) (*siteCA, error) {
	if !ValidHost(host) {
		return nil, engine.ErrInvalid
	}
	if e := s.checkCADirs(); e != nil {
		return nil, e
	}
	dir, e := filepath.Abs(filepath.Join(s.caRoot(), host))
	if e != nil {
		return nil, caStorage
	}
	empty := &siteCA{CAView: CAView{Host: host}}
	info, e := os.Lstat(dir)
	if os.IsNotExist(e) {
		return empty, nil
	}
	if e != nil || !info.IsDir() {
		return nil, caStorage
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return nil, caStorage
	}
	for _, entry := range entries {
		if entry.Name() == "ca.crt" {
			continue
		}
		switch filepath.Ext(entry.Name()) {
		case ".crt", ".cert", ".key":
			return nil, caStorage
		}
	}
	path := filepath.Join(dir, "ca.crt")
	info, e = os.Lstat(path)
	if os.IsNotExist(e) {
		return empty, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Size() > maxCABytes {
		return nil, caStorage
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		return nil, caStorage
	}
	// Expired records must remain visible for renewal and removal.
	ca, e := parseCA(host, raw, time.Time{})
	if e != nil {
		return nil, caStorage
	}
	ca.dir = dir
	return ca, nil
}

func (s *Accounts) CertDir(host string) (string, error) {
	ca, e := s.caFor(host)
	if e != nil {
		return "", e
	}
	return ca.dir, nil
}

func (s *Accounts) ListCAs() ([]CAView, error) {
	if e := s.checkCADirs(); e != nil {
		return nil, e
	}
	entries, e := os.ReadDir(s.caRoot())
	if e != nil && !os.IsNotExist(e) {
		return nil, caStorage
	}
	out := []CAView{}
	for _, entry := range entries {
		if !entry.IsDir() || !ValidHost(entry.Name()) {
			continue
		}
		ca, e := s.caFor(entry.Name())
		if e != nil {
			return nil, e
		}
		if ca.dir != "" {
			out = append(out, ca.CAView)
		}
	}
	return out, nil
}

// Writes run under the helper's engine lock, including the live TLS check.
// Compare both the installed revision and the exact preview being confirmed.
func (s *Accounts) SaveCA(ctx context.Context, p proxy.Policy, choice, host, contents, rev, confirm string) error {
	ca, e := parseCA(host, []byte(contents), time.Now())
	if e != nil {
		return e
	}
	if confirm != ca.Revision {
		return errors.New("请重新预览并确认要信任的证书")
	}
	old, e := s.caFor(host)
	if e != nil {
		return e
	}
	if old.Revision != rev {
		return caStale
	}
	if rev == "" {
		sites, e := s.ListCAs()
		if e != nil {
			return e
		}
		if len(sites) >= maxCASites {
			return errors.New("最多为 32 个仓库设置 CA")
		}
	}
	if e = ca.test(ctx, p, choice); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return unavailable
	}
	dir := filepath.Join(s.caRoot(), host)
	if os.MkdirAll(dir, 0700) != nil {
		return caStorage
	}
	f, e := os.CreateTemp(dir, ".writing-*")
	if e != nil {
		return caStorage
	}
	defer os.Remove(f.Name())
	_, e = f.Write(ca.raw)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return caStorage
	}
	if os.Rename(f.Name(), filepath.Join(dir, "ca.crt")) != nil {
		return caStorage
	}
	return nil
}

func (s *Accounts) RemoveCA(host, rev, confirm string) error {
	if confirm != host || rev == "" {
		return engine.ErrInvalid
	}
	old, e := s.caFor(host)
	if e != nil {
		return e
	}
	if old.Revision != rev {
		return caStale
	}
	if os.Remove(filepath.Join(old.dir, "ca.crt")) != nil {
		return caStorage
	}
	os.Remove(old.dir) // only if empty
	return nil
}

func (s *Accounts) TestCA(ctx context.Context, p proxy.Policy, choice, host, rev string) error {
	ca, e := s.caFor(host)
	if e != nil {
		return e
	}
	if rev == "" || rev != ca.Revision {
		return caStale
	}
	return ca.test(ctx, p, choice)
}

func (ca *siteCA) client(addr string) (*http.Client, error) {
	client, e := registryClient(addr)
	if e != nil || len(ca.certs) == 0 {
		return client, e
	}
	pool, e := x509.SystemCertPool()
	if e != nil {
		pool = x509.NewCertPool()
	}
	// The transport may also be used for a proxy or a token service. Only
	// accept chains under these additional roots for the registry hostname.
	hostname, _, _ := strings.Cut(registryHost(ca.Host), ":")
	for _, cert := range ca.certs {
		pool.AddCertWithConstraint(cert, func(chain []*x509.Certificate) error {
			if len(chain) == 0 {
				return wrongCA
			}
			return chain[0].VerifyHostname(hostname)
		})
	}
	transport := client.Transport.(*http.Transport)
	transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return client, nil
}

func (ca *siteCA) test(ctx context.Context, p proxy.Policy, choice string) error {
	routes, e := p.Route(choice, ca.Host+"/v2/", "")
	if e != nil {
		return e
	}
	for _, route := range routes {
		if ctx.Err() != nil {
			break
		}
		timeout := route.Timeout
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		attempt, cancel := context.WithTimeout(ctx, timeout)
		e = ca.probe(attempt, route.Address)
		cancel()
		if !errors.Is(e, unavailable) {
			return e
		}
	}
	return unavailable
}

// A successful connection using a public system root alone must not be
// mistaken for evidence that the proposed CA signs this registry.
func (ca *siteCA) probe(ctx context.Context, addr string) error {
	c, e := ca.client(addr)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+registryHost(ca.Host)+"/v2/", nil)
	if e != nil {
		return engine.ErrInvalid
	}
	res, e := c.Do(req)
	if e != nil {
		var certErr *tls.CertificateVerificationError
		if errors.As(e, &certErr) {
			return wrongCA
		}
		return unavailable
	}
	defer res.Body.Close()
	if res.TLS == nil || len(res.TLS.PeerCertificates) == 0 {
		return wrongCA
	}
	opt := x509.VerifyOptions{DNSName: req.URL.Hostname(), Roots: x509.NewCertPool(), Intermediates: x509.NewCertPool()}
	for _, cert := range ca.certs {
		opt.Roots.AddCert(cert)
	}
	for _, cert := range res.TLS.PeerCertificates[1:] {
		opt.Intermediates.AddCert(cert)
	}
	if _, e = res.TLS.PeerCertificates[0].Verify(opt); e != nil {
		return wrongCA
	}
	if res.StatusCode >= 500 || res.StatusCode == 407 {
		return unavailable
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusUnauthorized {
		return errors.New("仓库 /v2/ 未返回 200 或 401，请检查仓库地址及反向代理")
	}
	return nil
}
