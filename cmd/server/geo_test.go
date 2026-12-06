package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/v3danth/free-chat/internal/geo"
)

// A host that never downloaded the country database still starts, with
// flags off; a file that is there but damaged still stops the start.
func TestMissingGeoFileTurnsFlagsOff(t *testing.T) {
	loc, done, err := openGeo(filepath.Join(t.TempDir(), "missing.mmdb"), "flags off")
	if err != nil {
		t.Fatalf("a missing file stopped the start: %v", err)
	}
	defer done()
	if _, ok := loc.(geo.None); !ok {
		t.Fatalf("locator = %T, want geo.None", loc)
	}
	bad := filepath.Join(t.TempDir(), "bad.mmdb")
	if err := os.WriteFile(bad, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := openGeo(bad, "flags off"); err == nil {
		t.Fatal("a damaged file was accepted")
	}
}
