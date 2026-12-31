package web

import (
	"encoding/json"
	"flag"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

var updateGolden = flag.Bool("update", false, "rewrite web/testdata/golden")

type goldenResponse struct {
	Status      int            `json:"status"`
	ContentType string         `json:"content_type"`
	Body        map[string]any `json:"body"`
}

// normalizeBody replaces the values that change from run to run.
func normalizeBody(body map[string]any) {
	delete(body, "host") // hostname of the machine
	req, ok := body["request"].(map[string]any)
	if !ok {
		return
	}
	req["host"] = "<addr>"
	req["remote_addr"] = "<addr>"
	if headers, ok := req["headers"].(map[string]any); ok {
		delete(headers, "X-Request-Id")
		if _, ok := headers["Host"]; ok {
			headers["Host"] = "<addr>"
		}
	}
}

// The public API must not change across the refactor: compare every route of every
// framework with responses captured before it. Run with -update to rewrite the files.
func TestGoldenResponses(t *testing.T) {
	routes := []string{"/", "/health", "/logger?level=info", "/logger?level=debug", "/framework?name=%s", "/framework?name=bogus"}

	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			baseURL, _ := startTestServer(t, framework)
			got := map[string]goldenResponse{}

			for _, route := range routes {
				if route == "/framework?name=%s" {
					route = "/framework?name=" + framework // same framework: no switch
				}
				resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Get(baseURL + route)
				if err != nil {
					t.Fatal(err)
				}
				var body map[string]any
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatalf("%s: body is not JSON: %v", route, err)
				}
				_ = resp.Body.Close()
				mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
				normalizeBody(body)
				got[route] = goldenResponse{resp.StatusCode, mediaType, body}
			}

			path := filepath.Join("testdata", "golden", framework+".json")
			if *updateGolden {
				data, _ := json.MarshalIndent(got, "", "  ")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}

			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden (run with -update?): %v", err)
			}
			var want map[string]goldenResponse
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			gotJSON, _ := json.MarshalIndent(got, "", "  ")
			wantJSON, _ := json.MarshalIndent(want, "", "  ")
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("responses differ from %s\n--- got\n%s\n--- want\n%s", path, gotJSON, wantJSON)
			}
		})
	}
}
