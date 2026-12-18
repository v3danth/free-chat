package media

import (
	"os"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/mediapath"
)

type Media struct {
	ID      uint64
	OwnerID uint64
	// SourceID is the original a blurred copy was made from; zero for an
	// image that is not a blurred copy.
	SourceID uint64
	Key      string
	SHA256   []byte
	Width    int
	Height   int
	Bytes    int
	// DurationMS is a voice note's length; zero for an image.
	DurationMS int
	RemovedAt  *time.Time
	CreatedAt  time.Time
}

func (m Media) Animated() bool { return mediapath.Animated(m.Key) }
func (m Media) Library() bool  { return mediapath.LibraryGIF(m.Key) }
func (m Media) Voice() bool    { return mediapath.Voice(m.Key) }

// Attachment is an image or voice note cleared for sharing in chat. It
// carries no URL: the message it travels in decides who may open it.
type Attachment struct {
	ID       uint64
	Animated bool
	// Library is a moving GIF from the GIF library: public art, played
	// openly instead of held like a photo.
	Library bool
	// RoomGIF is a library GIF rated mild enough for a public room, the
	// only kind of file a room takes.
	RoomGIF    bool
	Voice      bool
	DurationMS int
}

func AttachmentOf(id uint64, key string, durationMS int) Attachment {
	return Attachment{ID: id, Animated: mediapath.Animated(key), Library: mediapath.LibraryGIF(key), RoomGIF: mediapath.RoomGIF(key), Voice: mediapath.Voice(key), DurationMS: durationMS}
}

// Viewer is the signed-in person opening an image.
type Viewer struct {
	ID   uint64
	Name string
	// Staff opens anyone's image. It is set only for staff whose second
	// step is on when STAFF_TWO_STEP asks for it (auth.Service.IsStaffReady).
	Staff bool
}

// Served is a file ready to send to one viewer: Body, bytes made for
// this viewer (a photo with their name drawn on it), or File, a stored
// file that goes out exactly as it is.
type Served struct {
	Body []byte
	// File, when set, is sent in place of Body, Size bytes of it. The
	// kernel sends it straight from the file (sendfile), so it is never
	// copied into the server's memory. Whoever holds a Served calls Close.
	File        *os.File
	Size        int64
	ContentType string
}

// Close releases File. A Served must be closed on every path, sent or
// not; one that holds only bytes has nothing to release.
func (s Served) Close() {
	if s.File != nil {
		_ = s.File.Close()
	}
}

// length is how many bytes the viewer gets.
func (s Served) length() int64 {
	if s.File != nil {
		return s.Size
	}
	return int64(len(s.Body))
}

var (
	ErrNotFound       = apperr.New(apperr.NotFound, "image not found")
	ErrTooLarge       = apperr.New(apperr.TooLarge, "image is too large")
	ErrInvalidType    = apperr.New(apperr.Unsupported, "only JPEG, PNG, GIF and WebP images are allowed")
	ErrHEIC           = apperr.New(apperr.Unsupported, "HEIC photos are not supported yet. Choose a JPEG or PNG.")
	ErrAnimatedWebP   = apperr.New(apperr.Unsupported, "Moving WebP images are not supported. Send it as a GIF.")
	ErrBannedImage    = apperr.New(apperr.Forbidden, "this image is not allowed")
	ErrNotOwner       = apperr.New(apperr.Forbidden, "you can only share images you uploaded")
	ErrRemoved        = apperr.New(apperr.Forbidden, "this image was removed")
	ErrMessageRemoved = apperr.New(apperr.Gone, "this message was removed")
	ErrMissingFile    = apperr.New(apperr.Invalid, "an image file is required")
	ErrUploadRate     = apperr.New(apperr.RateLimited, "too many uploads, try again in a few minutes")
	ErrAlreadyViewed  = apperr.New(apperr.Gone, "already opened. View-once photos and play-once voice notes open one time")
	ErrInvalidVoice   = apperr.New(apperr.Unsupported, "only voice notes recorded in Drift can be sent")
	ErrVoiceTooLong   = apperr.New(apperr.TooLarge, "voice notes can be up to 60 seconds")
	ErrMissingVoice   = apperr.New(apperr.Invalid, "a voice recording is required")
	ErrBlurAnimated   = apperr.New(apperr.Unsupported, "GIFs can't be blurred")
	ErrBlurredSize    = apperr.New(apperr.Invalid, "a blurred copy must be the same size as its photo")
	ErrBadVariant     = apperr.New(apperr.NotFound, "image not found")
)
