package server

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type urlImporter struct {
	client   *http.Client
	maxBytes int64
}

func newURLImporter(timeout time.Duration, maxBytes int64) *urlImporter {
	return &urlImporter{
		client:   &http.Client{Timeout: timeout},
		maxBytes: maxBytes,
	}
}

func (u *urlImporter) Import(ctx context.Context, rawURL string) ([]byte, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("only http and https URLs are allowed")
	}

	host := parsed.Hostname()
	if host == "" {
		return nil, fmt.Errorf("invalid host")
	}

	ips, err := net.LookupIP(host)
	if err != nil {
		return nil, fmt.Errorf("DNS lookup failed: %w", err)
	}
	for _, ip := range ips {
		if isDisallowedIP(ip) {
			return nil, fmt.Errorf("URL host resolves to internal IP range")
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("URL fetch failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("URL fetch failed with status %d", resp.StatusCode)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") {
		return nil, fmt.Errorf("HTML pages are not allowed; provide the raw spec URL")
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, u.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response body failed: %w", err)
	}
	if int64(len(body)) > u.maxBytes {
		return nil, fmt.Errorf("remote spec exceeds 5MB limit")
	}

	lowerBody := strings.ToLower(string(body))
	if strings.Contains(lowerBody, "<html") || strings.Contains(lowerBody, "<!doctype html") {
		return nil, fmt.Errorf("HTML pages are not allowed; provide the raw spec URL")
	}
	if !looksLikeSpec(lowerBody) {
		return nil, fmt.Errorf("body does not appear to be an OpenAPI/Swagger spec")
	}
	return body, nil
}

func looksLikeSpec(body string) bool {
	if strings.Contains(body, "openapi") {
		return true
	}
	re := regexp.MustCompile(`(?i)"swagger"\s*:\s*"2\.0"|swagger\s*:\s*['\"]?2\.0['\"]?`)
	return re.MatchString(body)
}

func isDisallowedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	v4 := ip.To4()
	if v4 == nil {
		if ip.IsPrivate() {
			return true
		}
		return false
	}
	switch {
	case v4[0] == 127:
		return true
	case v4[0] == 10:
		return true
	case v4[0] == 192 && v4[1] == 168:
		return true
	case v4[0] == 169 && v4[1] == 254:
		return true
	case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
		return true
	default:
		return false
	}
}
