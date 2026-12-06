package dictcomp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func available(body []byte) string {
	sum := sha256.Sum256(body)
	return ":" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// decode does what a browser does with a dcz body.
func decode(t *testing.T, body, dict []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(dict)
	if !bytes.HasPrefix(body, dczMagic) || !bytes.Equal(body[8:40], sum[:]) {
		t.Fatalf("dcz header wrong: % x", body[:min(len(body), 40)])
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderDictRaw(0, dict))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	out, err := dec.DecodeAll(body[40:], nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func bundle(version string) []byte {
	return []byte(strings.Repeat("export function draw(card){return card.name+' "+version+"';}\n", 300) + "// " + version)
}

func TestDeltaIsTheNewFileFromTheOld(t *testing.T) {
	s, err := Open(t.TempDir(), 5)
	if err != nil {
		t.Fatal(err)
	}
	old, next := bundle("v1"), bundle("v2")
	if err := s.Remember(old); err != nil {
		t.Fatal(err)
	}
	delta, ok := s.Delta(next, available(old))
	if !ok {
		t.Fatal("no delta for a kept dictionary")
	}
	if got := decode(t, delta, old); !bytes.Equal(got, next) {
		t.Fatal("the delta does not decode to the new file")
	}
	if len(delta) > len(next)/20 {
		t.Fatalf("delta is %d bytes for a %d-byte file that barely changed", len(delta), len(next))
	}
	if again, _ := s.Delta(next, available(old)); &again[0] != &delta[0] {
		t.Fatal("the same delta was built twice")
	}
}

func TestNoDeltaWithoutTheDictionary(t *testing.T) {
	s, _ := Open(t.TempDir(), 5)
	body := bundle("v2")
	for _, header := range []string{"", "nonsense", ":AAAA:", available(bundle("never kept"))} {
		if _, ok := s.Delta(body, header); ok {
			t.Errorf("delta for Available-Dictionary %q", header)
		}
	}
}

func TestDictionariesSurviveARestartAndAreBounded(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 2)
	for i, v := range []string{"v1", "v2", "v3"} {
		if err := s.Remember(bundle(v)); err != nil {
			t.Fatal(err)
		}
		// Distinct modification times, so the oldest is clear.
		_ = os.Chtimes(dir, time.Now(), time.Now())
		time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
	}
	again, err := Open(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.files) != 2 {
		t.Fatalf("kept %d files, want 2", len(again.files))
	}
	if _, ok := again.Delta(bundle("v4"), available(bundle("v1"))); ok {
		t.Fatal("the oldest version should have been dropped")
	}
	if _, ok := again.Delta(bundle("v4"), available(bundle("v3"))); !ok {
		t.Fatal("the newest version should survive a restart")
	}
}

// A chunk renamed with the same bytes (a file it imports was renamed) is
// sent as a delta of a few bytes against its old self.
func TestSameBytesUnderANewName(t *testing.T) {
	s, _ := Open(t.TempDir(), 5)
	body := bundle("v1")
	_ = s.Remember(body)
	delta, ok := s.Delta(body, available(body))
	if !ok || len(delta) > 100 { // the 40-byte header and a short zstd frame
		t.Fatalf("ok=%v, %d bytes", ok, len(delta))
	}
	if got := decode(t, delta, body); !bytes.Equal(got, body) {
		t.Fatal("does not decode to itself")
	}
}
