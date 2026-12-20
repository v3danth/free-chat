// Package wire is Drift's socket format: protobuf, written and read by
// hand. The schema (schema.go) is the one list of every message and
// field; the proto file, the page's table and the server's encoders all
// come from it. See docs/design/protobuf-frames.md.
//
// A WebSocket message holds one or more frames. Each frame is written as
// a protobuf field whose number says which frame it is and whose bytes
// are that frame's message, so the whole WebSocket message is one valid
// protobuf message (Batch in proto/drift.proto) and frames need nothing
// between them.
package wire

//go:generate go run ./gen

// Version counts the changes to the frames that a reader written for the
// frames before could not follow. A client names the version it reads
// when it opens the socket (wire=3), and the server tells it in hello.
// Add one whenever a frame a client already reads changes shape; a new
// frame, a new field or a new command needs no change, since readers
// skip what they do not know.
//
//	2 (2026-12-20): presence notices and history lines went short.
//	3 (2026-12-20): every frame is protobuf.
const Version = 3
