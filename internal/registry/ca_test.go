package registry

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MoeTwT/NekoPod/internal/proxy"
)

// Generate a separate issuer and server key for every test.
func testChain(t *testing.T, ip string) (string, tls.Certificate) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, e := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	leafKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: root.NotBefore, NotAfter: root.NotAfter, IPAddresses: []net.IP{net.ParseIP(ip)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true}
	cert, e := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), tls.Certificate{Certificate: [][]byte{cert}, PrivateKey: leafKey}
}

func TestCAInput(t *testing.T) {
	const host = "registry.example:5000"
	ca, leaf := testChain(t, "127.0.0.1")
	view, e := PreviewCA(host, strings.ReplaceAll(ca, "\n", "\r\n"))
	if e != nil || len(view.Certificates) != 1 || len(view.Certificates[0].Fingerprint) != 64 {
		t.Fatal(e)
	}
	other, e := PreviewCA("registry.example", ca)
	if e != nil || view.Revision == other.Revision {
		t.Fatal("not bound to host")
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "BEGIN CERTIFICATE") {
		t.Fatal("returned PEM")
	}
	for _, s := range []string{"", ca + ca, "junk" + ca, ca + "trailing", strings.Repeat(" ", maxCABytes) + ca,
		"-----BEGIN CERTIFICATE-----\ninvalid\n" + ca, ca + string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("invalid")})),
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Certificate[0]}))} {
		if _, e = PreviewCA(host, s); e == nil {
			t.Fatal("invalid certificate input")
		}
	}
	for _, site := range []string{"../etc", "https://registry.example", "registry.example:0", "registry.example/x", "user@registry.example"} {
		if _, e := PreviewCA(site, ca); e == nil {
			t.Fatal("unsafe authority")
		}
	}
	for _, now := range []time.Time{time.Now().Add(-time.Hour * 2), time.Now().Add(48 * time.Hour)} {
		if _, e := parseCA(host, []byte(ca), now); e == nil {
			t.Fatal("outside validity interval")
		}
	}
}

func testEndpoint(t *testing.T, cert tls.Certificate, status int) string {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v2/" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("probe outside boundary")
		}
		if status == 401 {
			w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
		}
		w.Header().Set("Location", "https://other.invalid/")
		w.WriteHeader(status)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestCASiteLifecycle(t *testing.T) {
	ca, cert := testChain(t, "127.0.0.1")
	other, _ := testChain(t, "127.0.0.1")
	host := testEndpoint(t, cert, 401)
	second := testEndpoint(t, cert, 200)
	a := Accounts{Dir: t.TempDir()}
	p := proxy.Policy{}
	ctx := t.Context()
	preview, e := PreviewCA(host, ca)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.SaveCA(ctx, p, "@direct", host, ca, "", ""); e == nil {
		t.Fatal("unconfirmed")
	}
	if e = a.SaveCA(ctx, p, "@direct", host, ca, "", preview.Revision); e != nil {
		t.Fatal(e)
	}
	b := Accounts{Dir: a.Dir}
	dir, e := b.CertDir(host)
	if e != nil || dir == "" {
		t.Fatal(e)
	}
	for path, mode := range map[string]os.FileMode{dir: 0700, filepath.Join(dir, "ca.crt"): 0600} {
		i, e := os.Stat(path)
		if e != nil || i.Mode().Perm() != mode {
			t.Fatal("permissions")
		}
	}
	if d, e := b.CertDir(second); e != nil || d != "" {
		t.Fatal("unexpected trust for other port")
	}
	isolated, e := b.caFor(second)
	if e != nil || isolated.challenge(ctx, "") == nil {
		t.Fatal("leaked trust")
	}
	if e = b.TestCA(ctx, p, "@direct", host, preview.Revision); e != nil {
		t.Fatal(e)
	}
	bad, _ := PreviewCA(host, other)
	if e = b.SaveCA(ctx, p, "@direct", host, other, preview.Revision, bad.Revision); !errors.Is(e, wrongCA) {
		t.Fatal("unrelated CA", e)
	}
	current, e := b.ListCAs()
	if e != nil || len(current) != 1 || current[0].Revision != preview.Revision {
		t.Fatal("failed replacement changed saved CA")
	}
	both, _ := PreviewCA(host, ca+other)
	if e = b.SaveCA(ctx, p, "@direct", host, ca+other, preview.Revision, both.Revision); e != nil {
		t.Fatal(e)
	}
	if e = a.SaveCA(ctx, p, "@direct", host, ca, preview.Revision, preview.Revision); e != caStale {
		t.Fatal("stale replacement")
	}
	if e = a.RemoveCA(host, preview.Revision, host); e != caStale {
		t.Fatal("stale deletion")
	}
	if e = a.RemoveCA(host, both.Revision, second); e == nil {
		t.Fatal("wrong confirmation")
	}
	if e = a.RemoveCA(host, both.Revision, host); e != nil {
		t.Fatal(e)
	}
	removed, e := a.caFor(host)
	if e != nil || removed.challenge(ctx, "") == nil {
		t.Fatal("trust after removal")
	}
	if _, e = os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("certificate directory remained")
	}
}

func TestCARejectsUnverifiedSite(t *testing.T) {
	for _, tc := range []struct {
		ip     string
		status int
	}{{"192.0.2.1", 200}, {"127.0.0.1", 302}, {"127.0.0.1", 404}} {
		ca, cert := testChain(t, tc.ip)
		site := testEndpoint(t, cert, tc.status)
		v, e := PreviewCA(site, ca)
		if e != nil {
			t.Fatal(e)
		}
		a := Accounts{Dir: t.TempDir()}
		if e = a.SaveCA(t.Context(), proxy.Policy{}, "@direct", site, ca, "", v.Revision); e == nil {
			t.Fatal("unverified site")
		}
		if items, e := a.ListCAs(); e != nil || len(items) != 0 {
			t.Fatal("unexpected write")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	ca, cert := testChain(t, "127.0.0.1")
	c, _ := parseCA(testEndpoint(t, cert, 200), []byte(ca), time.Now())
	if e := c.test(ctx, proxy.Policy{}, "@direct"); e == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestCARejectsUnexpectedFiles(t *testing.T) {
	a := Accounts{Dir: t.TempDir()}
	const site = "registry.example"
	target := t.TempDir()
	if e := os.Symlink(target, a.caRoot()); e != nil {
		t.Fatal(e)
	}
	if _, e := a.CertDir(site); !errors.Is(e, caStorage) {
		t.Fatal("followed CA root link")
	}
	if e := os.Remove(a.caRoot()); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(a.caRoot(), site)
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(target, filepath.Join(dir, "ca.crt")); e != nil {
		t.Fatal(e)
	}
	if _, e := a.CertDir(site); !errors.Is(e, caStorage) {
		t.Fatal("followed certificate link")
	}
	if e := os.Remove(filepath.Join(dir, "ca.crt")); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "other.crt"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := a.CertDir(site); !errors.Is(e, caStorage) {
		t.Fatal("accepted unexpected trust anchor")
	}
}
