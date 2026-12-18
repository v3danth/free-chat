// Package mediapath is the single definition of where image variants live on
// disk and at which URLs they are opened. It has no dependencies so any
// package can build media URLs without importing the media service.
//
// No image has a public URL. An image is opened either by its owner (and
// staff) by id, or by anyone else through a signed ticket that names who
// may open it (see package mediaticket). Both need a signed-in request.
package mediapath

import (
	"path"
	"strconv"
	"strings"
)

type Variant string

const (
	Full  Variant = "full"  // longest side 1280px
	Thumb Variant = "thumb" // longest side 320px
	// Original is not stored separately: it names the unblurred image
	// behind a blurred copy, open only to its owner and staff.
	Original Variant = "original"
)

// Variants are the files stored for every image.
var Variants = []Variant{Full, Thumb}

// AnimatedPrefix starts the key of an animated GIF. Keys are otherwise
// lowercase base32 (a-z, 2-7), so "0" never begins a still image's key and
// the key alone says which file type to serve: no column, no lookup.
const AnimatedPrefix = "0"

// LibraryGIFPrefix starts the key of an animated GIF copied from the GIF
// library (POST /gifs/import), which base32 never uses either. It is
// public art, not someone's photo, so the chat plays it openly.
const LibraryGIFPrefix = "8"

func Animated(key string) bool {
	return strings.HasPrefix(key, AnimatedPrefix) || LibraryGIF(key)
}

func LibraryGIF(key string) bool { return strings.HasPrefix(key, LibraryGIFPrefix) }

// RoomGIFPrefix starts the key of a library GIF that was imported for a
// room, so the library rated it mild enough for people who did not ask to
// see it (gifs.Room). It is a library GIF too: it begins with
// LibraryGIFPrefix, and the "0" after it is a character base32 never
// uses, so no other library key can begin this way.
const RoomGIFPrefix = LibraryGIFPrefix + "0"

func RoomGIF(key string) bool { return strings.HasPrefix(key, RoomGIFPrefix) }

// Voice notes are keyed the same way, by a first character base32 never
// uses: "1" for WebM (Chrome, Firefox, Android), "9" for MP4 (Safari).
// They have only a Full file, the recording as sent.
const (
	VoiceWebMPrefix = "1"
	VoiceMP4Prefix  = "9"
)

func Voice(key string) bool {
	return strings.HasPrefix(key, VoiceWebMPrefix) || strings.HasPrefix(key, VoiceMP4Prefix)
}

// kinds maps a key's first character to its file ending and type; any
// other first character is a still image.
var kinds = map[byte]struct{ ext, contentType string }{
	AnimatedPrefix[0]:   {".gif", "image/gif"},
	LibraryGIFPrefix[0]: {".gif", "image/gif"},
	VoiceWebMPrefix[0]:  {".webm", "audio/webm"},
	VoiceMP4Prefix[0]:   {".m4a", "audio/mp4"},
}

func kindOf(key string) (ext, contentType string) {
	if key != "" {
		if k, ok := kinds[key[0]]; ok {
			return k.ext, k.contentType
		}
	}
	return ".jpg", "image/jpeg"
}

// ContentType is the type a file stored under key is served as.
func ContentType(key string) string {
	_, ct := kindOf(key)
	return ct
}

// File is the path of a variant relative to the storage root.
func File(v Variant, key string) string {
	ext, _ := kindOf(key)
	return path.Join(string(v), key+ext)
}

// OwnURL opens one of the caller's own images (or any image, for staff).
func OwnURL(id uint64, v Variant) string {
	return "/media/own/" + strconv.FormatUint(id, 10) + "/" + string(v)
}

// TicketURL opens an image someone shared, with the ticket they were given.
func TicketURL(ticket string, v Variant) string {
	return "/media/t/" + ticket + "/" + string(v)
}
