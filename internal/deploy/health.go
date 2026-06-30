package deploy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

type HealthChecker interface {
	Check(ctx context.Context, slot Slot, healthPath string) error
}

type HTTPHealthChecker struct {
	Client  *http.Client
	Timeout time.Duration
}

func (h HTTPHealthChecker) Check(ctx context.Context, slot Slot, healthPath string) error {
	if slot.URL == "" {
		return fmt.Errorf("slot %s has no url", slot.Color)
	}
	endpoint, err := healthURL(slot.URL, healthPath)
	if err != nil {
		return err
	}
	timeout := h.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	client := h.Client
	if client == nil {
		client = http.DefaultClient
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create health request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("health request failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("health returned status %d", resp.StatusCode)
	}
	return nil
}

func healthURL(baseURL, healthPath string) (string, error) {
	if healthPath == "" {
		healthPath = "/health"
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("parse slot url: %w", err)
	}
	if base.Scheme == "" || base.Host == "" {
		return "", fmt.Errorf("slot url must include scheme and host: %q", baseURL)
	}
	base.Path = path.Join(strings.TrimRight(base.Path, "/"), healthPath)
	if !strings.HasPrefix(base.Path, "/") {
		base.Path = "/" + base.Path
	}
	return base.String(), nil
}
