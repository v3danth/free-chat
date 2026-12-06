// Package dictcomp sends an updated app bundle as the difference from the
// version the browser already has (Compression Dictionary Transport,
// RFC 9842: Chrome 130, Firefox 161). After a deploy a returning visitor
// downloaded the whole bundle again, 36.9 KB with Brotli; with the last
// version as the dictionary it is 1.8 KB (docs/perf/browser-research-2026-12.md).
//
// The server keeps the last few bundle files on disk, named by their
// SHA-256, so the versions browsers still hold survive a restart or a
// deploy. A browser that holds one says so in Available-Dictionary; the
// answer is zstd with that file as the dictionary ("dcz"). Browsers without
// support never send the header and get Brotli as before.
package dictcomp

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// Encoding is the Content-Encoding of a dictionary-compressed answer.
const Encoding = "dcz"

// dczMagic starts every dcz body, followed by the dictionary's SHA-256
// (RFC 9842, section 4.2), so a browser can check it used the right one.
var dczMagic = []byte{0x5e, 0x2a, 0x4d, 0x18, 0x20, 0x00, 0x00, 0x00}

// maxDeltas bounds the cache of answers built: one per (file, dictionary)
// pair seen, and a release has a handful of files.
const maxDeltas = 64

// Store keeps past bundle files and the answers made from them.
type Store struct {
	dir  string
	keep int

	mu     sync.Mutex
	files  map[[32]byte][]byte // by SHA-256
	deltas map[[64]byte][]byte // SHA-256 of file and of dictionary -> dcz body
}

// Open loads the files kept in dir, keeping the keep newest from now on.
func Open(dir string, keep int) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("make dictionary folder %s: %w", dir, err)
	}
	s := &Store{dir: dir, keep: keep, files: map[[32]byte][]byte{}, deltas: map[[64]byte][]byte{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read dictionary folder %s: %w", dir, err)
	}
	for _, e := range entries {
		sum, ok := parseName(e.Name())
		if !ok {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read dictionary %s: %w", e.Name(), err)
		}
		if sha256.Sum256(body) == sum { // a half-written file is skipped
			s.files[sum] = body
		}
	}
	return s, nil
}

// Remember keeps body as a dictionary for later versions, and drops the
// oldest files past keep.
func (s *Store) Remember(body []byte) error {
	sum := sha256.Sum256(body)
	s.mu.Lock()
	_, known := s.files[sum]
	s.mu.Unlock()
	if known {
		return nil
	}
	name := filepath.Join(s.dir, hex.EncodeToString(sum[:]))
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return fmt.Errorf("save dictionary: %w", err)
	}
	if err := os.Rename(tmp, name); err != nil {
		return fmt.Errorf("save dictionary: %w", err)
	}
	s.mu.Lock()
	s.files[sum] = body
	s.mu.Unlock()
	return s.prune()
}

// prune removes the oldest files past keep, by modification time.
func (s *Store) prune() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return fmt.Errorf("read dictionary folder: %w", err)
	}
	type kept struct {
		sum  [32]byte
		name string
		mod  int64
	}
	var all []kept
	for _, e := range entries {
		sum, ok := parseName(e.Name())
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		all = append(all, kept{sum, e.Name(), info.ModTime().UnixNano()})
	}
	if len(all) <= s.keep {
		return nil
	}
	slices.SortFunc(all, func(a, b kept) int { return cmp.Compare(b.mod, a.mod) })
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range all[s.keep:] {
		if err := os.Remove(filepath.Join(s.dir, k.name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("drop old dictionary: %w", err)
		}
		delete(s.files, k.sum)
	}
	return nil
}

// Delta is body compressed against the dictionary an Available-Dictionary
// header names, or false when that file is not kept. The dictionary may be
// body itself under its old name: esbuild renames a chunk whose bytes did
// not change when a file it imports is renamed, and the delta is then a
// few bytes.
func (s *Store) Delta(body []byte, availableDictionary string) ([]byte, bool) {
	dictSum, ok := parseAvailable(availableDictionary)
	if !ok {
		return nil, false
	}
	bodySum := sha256.Sum256(body)
	var key [64]byte
	copy(key[:32], bodySum[:])
	copy(key[32:], dictSum[:])
	s.mu.Lock()
	dict, have := s.files[dictSum]
	cached, done := s.deltas[key]
	s.mu.Unlock()
	if !have {
		return nil, false
	}
	if done {
		return cached, true
	}
	out, err := encode(body, dict, dictSum)
	if err != nil {
		return nil, false
	}
	s.mu.Lock()
	if len(s.deltas) >= maxDeltas {
		clear(s.deltas)
	}
	s.deltas[key] = out
	s.mu.Unlock()
	return out, true
}

// encode is the dcz body: the header, then a zstd frame using dict. The
// window covers the dictionary and the file, so every match can reach it.
func encode(body, dict []byte, dictSum [32]byte) ([]byte, error) {
	enc, err := zstd.NewWriter(nil,
		zstd.WithEncoderLevel(zstd.SpeedBestCompression),
		zstd.WithEncoderDictRaw(0, dict),
		zstd.WithWindowSize(windowFor(len(dict)+len(body))),
		zstd.WithEncoderCRC(false),
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = enc.Close() }() // EncodeAll needs no flush; Close only frees the encoder
	out := bytes.NewBuffer(make([]byte, 0, len(dczMagic)+32+len(body)/8))
	out.Write(dczMagic)
	out.Write(dictSum[:])
	return enc.EncodeAll(body, out.Bytes()), nil
}

// windowFor is the smallest zstd window (a power of two, at least 1 KB)
// that holds n bytes.
func windowFor(n int) int {
	w := zstd.MinWindowSize
	for w < n && w < zstd.MaxWindowSize {
		w <<= 1
	}
	return w
}

// parseAvailable reads Available-Dictionary, a structured-field byte
// sequence: ":<base64 of the SHA-256>:".
func parseAvailable(v string) ([32]byte, bool) {
	var sum [32]byte
	v = strings.TrimSpace(v)
	if len(v) < 2 || v[0] != ':' || v[len(v)-1] != ':' {
		return sum, false
	}
	raw, err := base64.StdEncoding.DecodeString(v[1 : len(v)-1])
	if err != nil || len(raw) != len(sum) {
		return sum, false
	}
	copy(sum[:], raw)
	return sum, true
}

func parseName(name string) ([32]byte, bool) {
	var sum [32]byte
	raw, err := hex.DecodeString(name)
	if err != nil || len(raw) != len(sum) {
		return sum, false
	}
	copy(sum[:], raw)
	return sum, true
}
