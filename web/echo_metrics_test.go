package web

import (
	"strings"
	"testing"
)

// Echo must expose its request counter on /metrics (defect 4.2).
func TestEchoMetricsContainRequestCounter(t *testing.T) {
	baseURL, _ := startTestServer(t, "echo")

	get(t, baseURL+"/", "")
	_, _, body := get(t, baseURL+"/metrics", "")

	if !strings.Contains(string(body), "go_hello_world_requests_total") {
		t.Errorf("/metrics has no go_hello_world_requests_total:\n%.2000s", body)
	}
}

// Starting echo again (a framework switch away and back) must not panic on
// duplicate metric registration and must still expose the counter.
func TestEchoRestartKeepsMetrics(t *testing.T) {
	for range 3 {
		baseURL, stop := startTestServer(t, "echo")
		get(t, baseURL+"/", "")
		_, _, body := get(t, baseURL+"/metrics", "")
		if !strings.Contains(string(body), "go_hello_world_requests_total") {
			t.Fatalf("/metrics has no request counter after restart:\n%.2000s", body)
		}
		stop()
	}
}
