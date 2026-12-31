package web

import (
	"strings"
	"testing"
)

// chi and gorilla share one net/http metrics middleware (task 6).
func TestSharedHTTPMetrics(t *testing.T) {
	for _, framework := range []string{"chi", "gorilla"} {
		t.Run(framework, func(t *testing.T) {
			baseURL, _ := startTestServer(t, framework)
			get(t, baseURL+"/", "")
			_, _, body := get(t, baseURL+"/metrics", "")
			text := string(body)

			for _, want := range []string{
				`go_hello_world_http_requests_total{method="GET",route="/",status="200"}`,
				`go_hello_world_http_request_duration_seconds_count{method="GET",route="/",status="200"}`,
			} {
				if !strings.Contains(text, want) {
					t.Errorf("/metrics lacks %s", want)
				}
			}
		})
	}
}
