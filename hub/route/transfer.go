package route

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// ProxyTransfer verifies that proxy p can actually fetch target over HTTPS and
// sustain payload transfer up to minBytes (capped at maxBytes) without stalling.
func ProxyTransfer(ctx context.Context, p C.Proxy, target *url.URL, minBytes, maxBytes int64, stall time.Duration) (int64, error) {
	if p == nil || target == nil {
		return 0, fmt.Errorf("invalid transfer arguments")
	}
	port := uint16(443)
	if ps := target.Port(); ps != "" {
		if n, err := strconv.Atoi(ps); err == nil && n > 0 && n <= 65535 {
			port = uint16(n)
		}
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
			md := &C.Metadata{
				NetWork: C.TCP,
				Host:    target.Hostname(),
				DstPort: port,
			}
			conn, err := p.DialContext(dialCtx, md)
			if err != nil {
				return nil, err
			}
			if stall > 0 {
				_ = conn.SetReadDeadline(time.Now().Add(stall))
			}
			return conn, nil
		},
	}
	defer transport.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return 0, err
	}
	client := &http.Client{Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	limit := maxBytes
	if limit <= 0 {
		limit = 256 * 1024
	}
	n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, limit))
	if err != nil && n < minBytes {
		return n, err
	}
	if minBytes > 0 && n < minBytes {
		return n, fmt.Errorf("short transfer: got %d < %d bytes", n, minBytes)
	}
	return n, nil
}
