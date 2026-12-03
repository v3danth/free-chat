package classifier

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPClientValidScores(t *testing.T) {
	for _, want := range []float64{0, 0.42, 0.85, 1} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("method = %s, want POST", r.Method)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != "jpeg-bytes" {
				t.Errorf("body = %q, err = %v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"score": `+formatScore(want)+`}`)
		}))
		c := NewHTTPClient(srv.URL, time.Second)
		got, err := c.Classify(context.Background(), []byte("jpeg-bytes"))
		srv.Close()
		if err != nil {
			t.Fatalf("score %v: unexpected err: %v", want, err)
		}
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func formatScore(v float64) string {
	switch v {
	case 0:
		return "0"
	case 1:
		return "1"
	case 0.42:
		return "0.42"
	default:
		return "0.85"
	}
}

func TestHTTPClientFailures(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		delay  time.Duration
	}{
		{"non-200", http.StatusInternalServerError, `{"error":"boom"}`, 0},
		{"malformed json", http.StatusOK, `{not-json`, 0},
		{"missing score", http.StatusOK, `{"ok":true}`, 0},
		{"score below zero", http.StatusOK, `{"score":-0.01}`, 0},
		{"score above one", http.StatusOK, `{"score":1.01}`, 0},
		{"timeout", http.StatusOK, `{"score":0.1}`, 150 * time.Millisecond},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.delay > 0 {
					select {
					case <-time.After(tt.delay):
					case <-r.Context().Done():
						return
					}
				}
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			c := NewHTTPClient(srv.URL, 40*time.Millisecond)
			if _, err := c.Classify(context.Background(), []byte("img")); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}

	t.Run("unreachable server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		addr := srv.URL
		srv.Close()
		c := NewHTTPClient(addr, 100*time.Millisecond)
		if _, err := c.Classify(context.Background(), []byte("img")); err == nil {
			t.Fatal("expected error for unreachable server, got nil")
		}
	})
}
