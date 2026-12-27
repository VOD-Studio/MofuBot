package outbound

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrPrivate 表示地址不是公开网站。
var ErrPrivate = errors.New("地址不是公开网站")

// PublicClient 只连接 allow 同意的地址，平时传 Public。
//
// 连接前检查解析出的地址，因此指向内网的域名、跳转和重新绑定都会被拒绝。
func PublicClient(allow func(netip.AddrPort) bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ip, err := netip.ParseAddrPort(address)
		if err != nil || !allow(ip) {
			return ErrPrivate
		}
		return nil
	}}
	return &http.Client{
		Timeout: 20 * time.Second,
		// 不使用代理：代理会替我们解析域名，检查就失效了。
		Transport: Retry(&http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second, MaxIdleConns: 10, IdleConnTimeout: 30 * time.Second, ForceAttemptHTTP2: true}),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
				return errors.New("跳转次数过多或协议不支持")
			}
			return nil
		},
	}
}

// reserved 是标准库没有归为内网、但同样不对外的地址段。
var reserved = func() (out []netip.Prefix) {
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "fec0::/10"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// Public 判断一个地址是不是公开网站，只有 80 和 443 端口算。
func Public(a netip.AddrPort) bool {
	ip := a.Addr().Unmap()
	if (a.Port() != 80 && a.Port() != 443) || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
