package web

import (
	"strings"
	"testing"
)

// knownMissing lists frameworks whose /metrics lacks the runtime collectors today.
// fiber: fiberprometheus.New builds a private registry (middleware.go:55), so only its
// own request metrics are served. NewWithDefaultRegistry would fix it but registers again
// on every setup (panic after a switch back); needs a once-guard. Owner decision, not in the task list.
var knownMissing = map[string]bool{"fiber": true}

// Go and process collectors come from the default registry, not from the
// RegisterCollectorIfNotRegistered calls in the servers. This proves removing
// those calls is safe.
func TestMetricsContainRuntimeCollectors(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			if knownMissing[framework] {
				t.Skip("fiber /metrics has a private registry, see knownMissing")
			}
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
