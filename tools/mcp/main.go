// Command nekopod-mcp is a read-only stdio adapter. No user-provided tool
// parameter can alter the transport, credential, resource or requested action.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type client struct {
	url, key string
	http     *http.Client
}

func load() (*client, error) {
	u, e := url.Parse(os.Getenv("NEKOPOD_URL"))
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("NEKOPOD_URL must be the DSM HTTPS origin")
	}
	path := os.Getenv("NEKOPOD_TOKEN_FILE")
	f, e := os.Lstat(path)
	if e != nil || !f.Mode().IsRegular() || runtime.GOOS != "windows" && f.Mode().Perm()&0077 != 0 || f.Size() > 128 {
		return nil, errors.New("use a private regular token file")
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, errors.New("cannot open credential file")
	}
	defer file.Close()
	entry, e := file.Stat()
	if e != nil || !os.SameFile(f, entry) {
		return nil, errors.New("credential file changed")
	}
	b, e := io.ReadAll(io.LimitReader(file, 129))
	token := strings.TrimSpace(string(b))
	if e != nil || !regexp.MustCompile("^np_[0-9a-f]{24}_[0-9a-f]{64}$").MatchString(token) {
		return nil, errors.New("invalid credential")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if ca := os.Getenv("NEKOPOD_CA_FILE"); ca != "" {
		pem, e := os.ReadFile(ca)
		cfg.ServerName = os.Getenv("NEKOPOD_TLS_NAME")
		cfg.RootCAs = x509.NewCertPool()
		if e != nil || !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid CA")
		}
	}
	return &client{"https://" + u.Host + "/webman/3rdparty/NekoPod/api.cgi?view=mcp", token, &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *client) status(ctx context.Context) (map[string]any, error) {
	req, e := http.NewRequestWithContext(ctx, "POST", c.url, nil)
	if e != nil {
		return nil, errors.New("invalid request")
	}
	req.Header.Set("X-NekoPod-Token", c.key)
	r, e := c.http.Do(req)
	if e != nil {
		return nil, errors.New("cannot reach DSM over verified HTTPS")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("DSM returned HTTP %d", r.StatusCode)
	}
	var data map[string]any
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&data) != nil || data["podman"] == nil {
		return nil, errors.New("invalid summary")
	}
	result := map[string]any{}
	for _, k := range []string{"podman", "cgroup", "seccomp", "apparmor", "total", "running", "paused", "stopped", "images", "networks", "volumes", "pods"} {
		result[k] = data[k]
	}
	return result, nil
}
func main() {
	c, e := load()
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "nekopod", Version: "0.1.0"}, nil)
	external := false
	mcp.AddTool(s, &mcp.Tool{Name: "nekopod_status", Description: "Read Podman version, security capabilities and resource counts. No names, credentials or logs.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &external}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		v, e := c.status(ctx)
		return nil, v, e
	})
	if e = s.Run(context.Background(), &mcp.StdioTransport{}); e != nil {
		fmt.Fprintln(os.Stderr, "MCP session ended")
		os.Exit(1)
	}
}
