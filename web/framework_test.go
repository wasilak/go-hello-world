package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/web/common"
)

func get(t *testing.T, url, authorization string) (int, string, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), body
}

// An unknown framework name must give a 4xx JSON error, send nothing to the
// switch channel and leave the server answering (defect 4.1).
func TestUnknownFrameworkIsRejected(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			// Buffered, no reader: a send would succeed silently, so check the channel after.
			common.FrameworkChannel = make(chan string, 1)
			baseURL, _ := startTestServer(t, framework)

			status, ct, body := get(t, baseURL+"/framework?name=bogus", "")
			if status < 400 || status > 499 {
				t.Fatalf("status = %d, want 4xx: %s", status, body)
			}
			if !strings.HasPrefix(ct, "application/json") {
				t.Errorf("content-type = %q, want application/json", ct)
			}
			var v struct {
				Error   string   `json:"error"`
				Allowed []string `json:"allowed"`
			}
			mustJSON(t, body, &v)
			if v.Error == "" || len(v.Allowed) != len(testFrameworks) {
				t.Errorf("unexpected error body: %s", body)
			}
			if len(common.FrameworkChannel) != 0 {
				t.Errorf("unknown name was sent to the switch channel")
			}
			if status, _, _ := get(t, baseURL+"/health", ""); status != http.StatusOK {
				t.Errorf("/health after bogus name = %d, want 200", status)
			}
		})
	}
}

// With an admin token set, /logger and /framework need Authorization: Bearer <token>.
func TestAdminToken(t *testing.T) {
	const token = "s3cret"
	withToken := func(o *common.FrameworkOptions) { o.AdminToken = token }

	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			common.FrameworkChannel = make(chan string, 1)
			baseURL, _ := startTestServer(t, framework, withToken)

			for _, path := range []string{"/logger?level=info", "/framework?name=" + framework} {
				cases := []struct {
					name, auth string
					want       int
				}{
					{"missing", "", http.StatusUnauthorized},
					{"wrong", "Bearer nope", http.StatusForbidden},
					{"wrong scheme", "Basic " + token, http.StatusForbidden},
					{"correct", "Bearer " + token, http.StatusOK},
				}
				for _, c := range cases {
					if status, _, body := get(t, baseURL+path, c.auth); status != c.want {
						t.Errorf("%s %s: status = %d, want %d: %s", path, c.name, status, c.want, body)
					}
				}
			}
			for _, path := range []string{"/", "/health", "/metrics"} {
				if status, _, _ := get(t, baseURL+path, ""); status != http.StatusOK {
					t.Errorf("%s without token = %d, want 200", path, status)
				}
			}
		})
	}
}

// Switching through RunWebServer visits every framework and keeps serving.
func TestSwitchAcrossFrameworks(t *testing.T) {
	addr := freeAddr(t)
	baseURL := "http://" + addr
	common.FrameworkChannel = make(chan string)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		RunWebServer(ctx, common.FrameworkOptions{
			ListenAddr:     addr,
			Tracer:         newTestTracer(),
			TraceProvider:  newTestTraceProvider(),
			LogLevelConfig: newTestLevelVar(),
		})
	}()
	t.Cleanup(func() { cancel(); <-done })

	common.FrameworkChannel <- "gorilla"
	waitFramework(t, baseURL, "gorilla")

	for _, next := range []string{"echo", "gin", "chi", "fiber", "gorilla"} {
		status, _, body := get(t, baseURL+"/framework?name="+next, "")
		if status != http.StatusOK {
			t.Fatalf("switch to %s: status %d: %s", next, status, body)
		}
		var v struct {
			Current string `json:"framework_current"`
		}
		mustJSON(t, body, &v)
		if v.Current != next {
			t.Fatalf("framework_current = %q, want %q", v.Current, next)
		}
		waitFramework(t, baseURL, next)
	}
}

func waitFramework(t *testing.T, baseURL, want string) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	var got string
	for time.Now().Before(end) {
		client := &http.Client{Timeout: 500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
		if resp, err := client.Get(baseURL + "/"); err == nil {
			var v struct{ Framework string }
			_ = json.NewDecoder(resp.Body).Decode(&v)
			_ = resp.Body.Close()
			got = v.Framework
			if got == want {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("framework = %q after 5s, want %q", got, want)
}
