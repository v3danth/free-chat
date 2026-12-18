package gifs

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"
)

// fakeProvider answers with file, and records the audience of each search
// so a test can see what the library was asked.
type fakeProvider struct {
	file     string
	searched *[]Audience
}

func (f fakeProvider) search(_ context.Context, q, _ string, aud Audience) (Page, error) {
	if f.searched != nil {
		*f.searched = append(*f.searched, aud)
	}
	return Page{Results: []Result{{ID: q + map[Audience]string{Private: "-adult", Room: "-mild"}[aud]}}}, nil
}
func (f fakeProvider) fileURL(context.Context, string, Audience) (string, error) { return f.file, nil }
func (fakeProvider) mediaHost(host string) bool                                  { return host == "media.example.com" }

func TestDisabledLibrary(t *testing.T) {
	lib, err := New("", "")
	if err != nil || lib != nil {
		t.Fatalf("empty config must disable, got %v %v", lib, err)
	}
	if _, err := lib.Search(context.Background(), "x", "", Private); !errors.Is(err, ErrDisabled) {
		t.Errorf("search on a disabled library: %v", err)
	}
	if _, err := New("bogus", "k"); err == nil {
		t.Error("unknown provider accepted")
	}
}

func TestFetchOnlyFromMediaHosts(t *testing.T) {
	for _, file := range []string{
		"http://media.example.com/a.gif",  // not https
		"https://evil.example.org/a.gif",  // another host
		"https://127.0.0.1/a.gif",         // internal address
		"https://media.example.com.evil/", // look-alike
	} {
		lib := &Library{p: fakeProvider{file: file}}
		if _, err := lib.Fetch(context.Background(), "abc", 1<<20, Private); !errors.Is(err, ErrLibrary) {
			t.Errorf("%s: fetched (%v)", file, err)
		}
	}
	lib := &Library{p: fakeProvider{}}
	if _, err := lib.Fetch(context.Background(), "../etc", 1<<20, Private); !errors.Is(err, ErrBadID) {
		t.Errorf("bad id: %v", err)
	}
	u, _ := url.Parse("https://MEDIA.example.com/x.gif")
	if !lib.allowed(u) {
		t.Error("host match must ignore case")
	}
}

func TestProviderHosts(t *testing.T) {
	g := giphy{}
	for host, want := range map[string]bool{"media0.giphy.com": true, "i.giphy.com": true, "giphy.com": false, "media.giphy.com.evil.io": false} {
		if g.mediaHost(host) != want {
			t.Errorf("giphy %s = %v", host, !want)
		}
	}
}

// The picker shows the WebP copy, far smaller than the GIF, and falls
// back to the GIF when GIPHY has none.
func TestPreviewPrefersWebP(t *testing.T) {
	both := giphyRendition{URL: "https://media0.giphy.com/a/200w.gif", WebP: "https://media0.giphy.com/a/200w.webp"}
	if got := previewURL(both); got != both.WebP {
		t.Errorf("previewURL = %q, want the WebP", got)
	}
	gifOnly := giphyRendition{URL: "https://media0.giphy.com/b/200w.gif"}
	if got := previewURL(gifOnly); got != gifOnly.URL {
		t.Errorf("previewURL = %q, want the GIF", got)
	}
}

// A page found for a private chat may hold adult GIFs, so it must never
// be served from the cache to a room that asks for the same words.
func TestARoomNeverGetsAPrivateChatsPage(t *testing.T) {
	var searched []Audience
	lib := &Library{p: fakeProvider{searched: &searched}, cache: map[string]cached{}}
	ctx := context.Background()
	for _, aud := range []Audience{Private, Room, Private, Room} {
		page, err := lib.Search(ctx, "wink", "", aud)
		if err != nil {
			t.Fatal(err)
		}
		want := map[Audience]string{Private: "wink-adult", Room: "wink-mild"}[aud]
		if len(page.Results) != 1 || page.Results[0].ID != want {
			t.Fatalf("audience %d got %+v, want %s", aud, page.Results, want)
		}
	}
	if len(searched) != 2 {
		t.Fatalf("the library was asked %d times, want once per audience", len(searched))
	}
}

func TestGiphyRatings(t *testing.T) {
	if got := giphyRating(Private); got != "r" {
		t.Errorf("private chats ask for %q, want r", got)
	}
	if got := giphyRating(Room); got != "pg-13" {
		t.Errorf("rooms ask for %q, want pg-13", got)
	}
	for _, adult := range []string{"r", "", "nc-17"} {
		if slices.Contains(giphyRoomRatings, adult) {
			t.Errorf("rating %q is let into rooms", adult)
		}
	}
}
