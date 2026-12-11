package fanout

import "time"

// ReadHandler gets what a Reader reads from one connection: each message
// in order, on a worker goroutine, then Closed once, after the last one.
// payload is only valid during the call: it is reused afterwards.
type ReadHandler interface {
	Message(payload []byte)
	Closed()
}

// ReaderOptions tune a Reader. Zero values take the defaults.
type ReaderOptions struct {
	Limit       int           // the longest message, compressed or not (default 16 KB)
	IdleTimeout time.Duration // how long a connection is kept without a pong (default 60 s)
	MaxWaiting  int           // messages that may wait for one handler; at that, its socket is left unread until the handler catches up (default 64)
	Workers     int           // goroutines kept to run handlers; more start while these are all inside one (default 4 per GOMAXPROCS)
}
