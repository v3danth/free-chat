package media

import (
	"context"
	"errors"
	"testing"
)

// A GIF from the GIF library is keyed as library art, so the chat plays
// it openly; the same GIF from someone's own gallery stays a private
// photo (F134).
func TestOnlyLibraryGIFsAreLibraryArt(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	moving := encodeGIF(t, 8, 8, 3)
	own, err := s.Upload(ctx, owner, moving)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := s.ImportGIF(ctx, owner, moving, false)
	if err != nil {
		t.Fatal(err)
	}
	if own.Library() || !own.Animated() {
		t.Fatalf("a gallery GIF: library %v, animated %v; want a moving private photo", own.Library(), own.Animated())
	}
	if !lib.Library() || !lib.Animated() {
		t.Fatalf("a library GIF: library %v, animated %v; want moving library art", lib.Library(), lib.Animated())
	}
	if a := AttachmentOf(lib.ID, lib.Key, 0); !a.Library || !a.Animated || a.RoomGIF {
		t.Fatalf("the library GIF's attachment = %+v, want Library and Animated, not RoomGIF", a)
	}
	// Only a GIF imported for a room may be shown in one; it is library
	// art like any other.
	forRoom, err := s.ImportGIF(ctx, owner, moving, true)
	if err != nil {
		t.Fatal(err)
	}
	if a := AttachmentOf(forRoom.ID, forRoom.Key, 0); !a.RoomGIF || !a.Library || !a.Animated {
		t.Fatalf("the room GIF's attachment = %+v, want RoomGIF, Library and Animated", a)
	}
	if a := AttachmentOf(own.ID, own.Key, 0); a.RoomGIF {
		t.Fatal("a gallery GIF is marked fit for a room")
	}
	still, err := s.ImportGIF(ctx, owner, encodeGIF(t, 8, 8, 1), true)
	if err != nil {
		t.Fatal(err)
	}
	if still.Library() {
		t.Fatal("a still library image is marked as moving library art")
	}
}

// GIFs have their own limit, so sending a few does not use up the photo
// limit, and photos do not use up the GIF limit (F134).
func TestGIFsHaveTheirOwnLimit(t *testing.T) {
	s, _ := newTestService(t)
	// 30 photos in ten minutes (owner, 2026-12-12; it was 6, which a few
	// minutes of sharing photos in one chat used up).
	for i := range 30 {
		if err := s.Admit(owner); err != nil {
			t.Fatalf("photo %d: %v", i+1, err)
		}
	}
	if err := s.Admit(owner); !errors.Is(err, ErrUploadRate) {
		t.Fatalf("a 31st photo: %v, want ErrUploadRate", err)
	}
	for i := range 30 {
		if err := s.AdmitGIF(owner); err != nil {
			t.Fatalf("GIF %d after the photo limit: %v", i+1, err)
		}
	}
	if err := s.AdmitGIF(owner); !errors.Is(err, ErrUploadRate) {
		t.Fatalf("a 31st GIF: %v, want ErrUploadRate", err)
	}
}
