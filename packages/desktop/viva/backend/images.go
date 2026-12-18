package backend

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

var excludedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2001:10::/28"), netip.MustParsePrefix("2001:20::/28"),
}

func publicAddr(a netip.Addr) bool {
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.Zone() != "" {
		return false
	}
	if a.Is6() {
		b := a.As16()
		if b[0]&0xe0 != 0x20 {
			return false
		}
		if b[0] == 32 && b[1] == 2 {
			return publicAddr(netip.AddrFrom4([4]byte(b[2:6])))
		}
	}
	for _, p := range excludedNetworks {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
func imageURL(u *url.URL) bool {
	host := strings.TrimRight(strings.ToLower(u.Hostname()), ".")
	return (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && (strings.Contains(host, ".") || strings.Contains(host, ":")) && !strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".internal")
}

// 每次连接都固定到本次检查通过的解析结果，重定向也要重新校验。
func dialImage(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if !publicAddr(ip.Unmap()) {
			return nil, errors.New("图片地址不可用")
		}
	}
	for _, ip := range ips {
		var c net.Conn
		c, err = (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
	}
	return nil, errors.New("图片连接失败")
}
func imageData(ctx context.Context, raw string) (string, string) {
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil || !imageURL(req.URL) {
		return "", ""
	}
	req.Header.Set("Accept", "image/*,*/*;q=0.5")
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: dialImage, DisableKeepAlives: true}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !imageURL(req.URL) || len(via) > 3 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return "", ""
	}
	defer res.Body.Close()
	const limit = 10 << 20
	if res.StatusCode/100 != 2 || res.ContentLength > limit {
		return "", ""
	}
	mime := strings.TrimSpace(strings.ToLower(strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0]))
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return "", ""
	}
	if mime == "" || mime == "application/octet-stream" {
		mime = http.DetectContentType(data)
		if len(data) > 12 && string(data[4:12]) == "ftypavif" {
			mime = "image/avif"
		}
	}
	if !strings.HasPrefix(mime, "image/") || strings.Contains(mime, "svg") {
		return "", ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), mime
}
func (s *service) images(ctx context.Context, payload M) error {
	pending := map[string][]M{}
	for _, msg := range maps(payload["messages"]) {
		for _, a := range maps(msg["attachments"]) {
			raw := str(a["sourceUrl"])
			if raw == "" || truth(a["dataUrl"]) {
				continue
			}
			if _, ok := pending[raw]; !ok {
				exists, err := s.HasAttachment(str(payload["platform"]), str(payload["externalId"]), raw)
				if err != nil {
					return err
				}
				if exists {
					continue
				}
			}
			pending[raw] = append(pending[raw], a)
		}
	}
	var jobs sync.WaitGroup
	slots := make(chan struct{}, 4)
	for raw, items := range pending {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		jobs.Go(func() {
			defer func() { <-slots }()
			data, mime := imageData(ctx, raw)
			if data != "" {
				for _, a := range items {
					a["dataUrl"] = data
					if !truth(a["mimeType"]) {
						a["mimeType"] = mime
					}
				}
			}
		})
	}
	jobs.Wait()
	return ctx.Err()
}
