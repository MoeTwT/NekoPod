package engine

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/MoeTwT/NekoPod/internal/tcpproxy"
)

// RuntimeProxy is a credential-free snapshot. Registry authentication, proxy
// accounts, host environment and routing rules never participate in a run.
type RuntimeProxy struct {
	Transparent bool `json:",omitempty"`
	Endpoint    string
	NoProxy     string
}

const runtimeProxyLabel = "io.nekopod.runtime-proxy=v1"

var proxyHostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

// Some clients interpret hexadecimal and abbreviated IPv4 as addresses.
var numericHost = regexp.MustCompile(`(?i)^(0x[0-9a-f]+|[0-9]+)(\.(0x[0-9a-f]+|[0-9]+))*$`)
var invalidEndpoint = errors.New("运行时代理需填写 HTTP、HTTPS、SOCKS5 或 SOCKS5h 地址和端口，不能含凭据或路径")

func validProxyHost(host string) bool {
	if ip, e := netip.ParseAddr(host); e == nil {
		return ip.Zone() == ""
	}
	if host == "" || len(host) > 253 || numericHost.MatchString(host) {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !proxyHostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func validProxyPort(port string) bool {
	n, e := strconv.ParseUint(port, 10, 16)
	return e == nil && n > 0 && port[0] != '0'
}

func validBypass(value string) bool {
	if _, e := netip.ParsePrefix(value); e == nil {
		return true
	}
	if host, port, e := net.SplitHostPort(value); e == nil {
		if !validProxyPort(port) {
			return false
		}
		value = host
	}
	return validProxyHost(strings.TrimPrefix(value, "."))
}

func (p RuntimeProxy) Validate() error {
	if p == (RuntimeProxy{}) {
		return nil
	}
	if len(p.Endpoint) > 512 || strings.ContainsAny(p.Endpoint, "?#@%\\") {
		return invalidEndpoint
	}
	u, e := url.Parse(p.Endpoint)
	if e != nil || u.User != nil || u.Path != "" || !validProxyHost(u.Hostname()) || !validProxyPort(u.Port()) || p.Endpoint != u.Scheme+"://"+net.JoinHostPort(u.Hostname(), u.Port()) {
		return invalidEndpoint
	}
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return invalidEndpoint
	}
	host := strings.ToLower(u.Hostname())
	ip, _ := netip.ParseAddr(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || ip.Unmap().IsLoopback() || ip.Unmap().IsUnspecified() || ip.Unmap().IsMulticast() {
		return errors.New("容器不能通过回环或监听地址访问 NAS 代理，请使用可达的网关或局域网地址，并在代理端允许容器网段")
	}
	if p.Transparent {
		_, e := tcpproxy.Parse(p.Endpoint + "|" + p.NoProxy)
		return e
	}
	if p.NoProxy != "" {
		list := strings.Split(p.NoProxy, ",")
		if len(p.NoProxy) > 1024 || len(list) > 64 {
			return errors.New("代理绕过列表最多 64 项、1024 字节")
		}
		for _, v := range list {
			if !validBypass(v) {
				return errors.New("绕过列表请用逗号分隔主机、域名、IP 或 CIDR，不能包含空项或通配符")
			}
		}
	}
	return nil
}

var runtimeKeys = []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"}

func (q Request) runtimeArgs(args []string) ([]string, error) {
	p := q.RuntimeProxy
	if p == (RuntimeProxy{}) {
		return args, nil
	}
	if e := p.Validate(); e != nil {
		return nil, e
	}
	if q.Network == "none" {
		return nil, errors.New("无网络容器无法使用运行时代理")
	}
	for _, v := range q.Env {
		key, _, _ := strings.Cut(v, "=")
		for _, k := range runtimeKeys {
			if strings.EqualFold(key, k) {
				return nil, errors.New("运行时代理与手动设置的代理环境变量冲突，请只保留一种方式")
			}
		}
	}
	if p.Transparent {
		if q.Pod != "" {
			return nil, errors.New("Pod 成员共享网络，无法单独开启透明代理")
		}
		return append(args, "--annotation", tcpproxy.Annotation+"="+p.Endpoint+"|"+p.NoProxy), nil
	}
	args = append(args, "--label", runtimeProxyLabel)
	for _, k := range runtimeKeys {
		v := p.Endpoint
		if strings.EqualFold(k, "no_proxy") {
			v = p.NoProxy
		}
		args = append(args, "--env", k+"="+v)
	}
	return args, nil
}
