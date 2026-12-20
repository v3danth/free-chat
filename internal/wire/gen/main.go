// Command gen writes the files that come from the schema: the proto file,
// the page's table and the page's reader. Run it with `go generate ./internal/wire`.
package main

import (
	"log"
	"os"

	"github.com/v3danth/free-chat/internal/wire"
)

func main() {
	// go generate runs in internal/wire.
	files := map[string]string{
		"../../proto/drift.proto":       wire.ProtoFile(),
		"../../web/core/wire_schema.js": wire.SchemaJS(),
		"../../web/core/wire_reader.js": wire.ReaderJS(),
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			log.Fatalf("write %s: %v", path, err)
		}
	}
}
