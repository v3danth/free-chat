package static

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/v3danth/free-chat/internal/dictcomp"
)

// After a rebuild, a browser holding the old bundle gets the new one as a
// dcz delta against it; one without a kept version gets it as before. Both
// are told the file may be the next version's dictionary.
func TestNewBundleIsSentAsADeltaFromTheOld(t *testing.T) {
	root, s := newBundledSite(t)
	store, err := dictcomp.Open(t.TempDir(), 8)
	if err != nil {
		t.Fatal(err)
	}
	s.UseDictionaries(store)
	var first string
	var old []byte

	// A bundle big enough that compression pays, as a real one is. The
	// text is in the greeting app.js uses, so the bundler keeps it.
	var lines strings.Builder
	for i := range 400 {
		lines.WriteString("line " + strconv.Itoa(i) + " of a fairly long text that a real bundle would hold. ")
	}
	greeting := func(word string) string {
		return "export const greeting = '" + lines.String() + word + "';\n"
	}
	writeFiles(t, root, map[string]string{"state.js": greeting("hello")})
	touchLater(t, filepath.Join(root, "state.js"))
	get(s, "/app.js", nil)
	first = "/app." + hashOf(t, s) + ".js"
	old = get(s, first, nil).Body.Bytes()

	writeFiles(t, root, map[string]string{"state.js": greeting("goodbye")})
	touchLater(t, filepath.Join(root, "state.js"))
	get(s, "/app.js", nil) // triggers the rebuild, which keeps the new release too
	second := "/app." + hashOf(t, s) + ".js"
	current := get(s, second, nil).Body.Bytes()

	sum := sha256.Sum256(old)
	header := map[string]string{
		"Accept-Encoding":      "gzip, br, zstd, dcb, dcz",
		"Available-Dictionary": ":" + base64.StdEncoding.EncodeToString(sum[:]) + ":",
	}
	rec := get(s, second, header)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "dcz" {
		t.Fatalf("status %d, encoding %q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Available-Dictionary") || !strings.Contains(rec.Header().Get("Use-As-Dictionary"), `match="/app.*.js"`) {
		t.Fatalf("headers: %v", rec.Header())
	}
	body := rec.Body.Bytes()
	dec, _ := zstd.NewReader(nil, zstd.WithDecoderDictRaw(0, old))
	defer dec.Close()
	got, err := dec.DecodeAll(body[40:], nil)
	if err != nil || !bytes.Equal(got, current) {
		t.Fatalf("the delta does not decode to the new bundle: %v", err)
	}
	if len(body) >= len(current)/4 {
		t.Fatalf("delta %d bytes for a %d-byte bundle", len(body), len(current))
	}

	plain := get(s, second, map[string]string{"Accept-Encoding": "br"})
	if plain.Header().Get("Content-Encoding") == "dcz" || plain.Header().Get("Use-As-Dictionary") == "" {
		t.Fatalf("a browser without a dictionary: %v", plain.Header())
	}
	if page := get(s, "/", nil); page.Header().Get("Use-As-Dictionary") != "" {
		t.Fatal("the page itself must not become a dictionary")
	}
}
