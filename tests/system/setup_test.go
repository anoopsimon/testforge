//go:build system

package system_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var (
	testBaseURL string
	repoRoot    string
	httpClient  = &http.Client{Timeout: 15 * time.Second}
)

func TestMain(m *testing.M) {
	repoRoot = detectRepoRoot()
	testBaseURL = strings.TrimSpace(os.Getenv("TESTFORGE_BASE_URL"))
	if testBaseURL == "" {
		testBaseURL = "http://localhost:8089"
	}

	if err := waitForInfra(testBaseURL, 45*time.Second); err != nil {
		fmt.Fprintf(os.Stderr, "system test infra check failed: %v\n", err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

func waitForInfra(baseURL string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		if err := checkEndpoint(baseURL + "/healthz"); err != nil {
			lastErr = err
			time.Sleep(800 * time.Millisecond)
			continue
		}
		if err := checkEndpoint(baseURL + "/readyz"); err != nil {
			lastErr = err
			time.Sleep(800 * time.Millisecond)
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("timeout waiting for infra")
	}
	return lastErr
}

func infraUpHook(t *testing.T) {
	t.Helper()
	if err := checkEndpoint(testBaseURL + "/healthz"); err != nil {
		t.Fatalf("infra hook healthz failed: %v", err)
	}
	if err := checkEndpoint(testBaseURL + "/readyz"); err != nil {
		t.Fatalf("infra hook readyz failed: %v", err)
	}
}

func checkEndpoint(u string) error {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("unexpected status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func detectRepoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
