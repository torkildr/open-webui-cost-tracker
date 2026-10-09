package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// HealthURL is the local URL of GET /api/health for a server listening on
// listenAddr under basePath. Wildcard and empty hosts are probed on loopback.
func HealthURL(listenAddr, basePath string) (string, error) {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "", fmt.Errorf("LISTEN_ADDR %q: %w", listenAddr, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
		if ip != nil && ip.To4() == nil {
			host = "::1"
		}
	}
	return "http://" + net.JoinHostPort(host, port) + basePath + "/api/health", nil
}

// Probe performs the container healthcheck: GET url must return 200. The
// runtime image has no shell or HTTP client, so the binary probes itself
// (`tracker healthcheck`).
func Probe(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return nil
}
