package main

import (
	"context"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A bot whose run ends logs out, so the server frees its name at once.
// Otherwise, after a visit of NAME_HOLD_AFTER or more, the name waits
// REJOIN_GRACE for a return that never comes, and the next run could not
// sign that persona up. The run's context is already over when it does,
// as after -for runs out or Ctrl-C.
func TestBotLogsOutWhenItsRunEnds(t *testing.T) {
	logouts := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/auth/logout" {
			select {
			case logouts <- r.Header.Get("Authorization"):
			default: // a second logout; the check below sees the first
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	b := &bot{cfg: config{server: srv.URL, pace: time.Hour}, name: "ada", token: "ada-token", tally: newTally(),
		rng: rand.New(rand.NewPCG(1, 2)), frames: make(chan frame), due: make(chan move)}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.run(ctx)
	select {
	case got := <-logouts:
		if got != "Bearer ada-token" {
			t.Fatalf("logout sent Authorization %q", got)
		}
	default:
		t.Fatal("the bot did not log out when its run ended")
	}
}
