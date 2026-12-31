package web

import (
	"strings"
	"testing"
)

// Go and process collectors come from the default registry, so the servers
// do not register them again.
func TestMetricsContainRuntimeCollectors(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			baseURL, _ := startTestServer(t, framework)
			_, _, body := get(t, baseURL+"/metrics", "")

			for _, name := range []string{"go_goroutines", "process_cpu_seconds_total"} {
				if !strings.Contains(string(body), name) {
					t.Errorf("/metrics lacks %s", name)
				}
			}
		})
	}
}
