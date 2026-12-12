// Package protobench measures protobuf against JSON for Drift's two busiest
// messages: a room line going out and a chat command coming in. It is its
// own module so the server does not depend on protobuf
// (docs/perf/protobuf-2026-12-12.md).
package protobench
