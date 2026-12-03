package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"math"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/database/dbtest"
	"github.com/v3danth/free-chat/internal/mediapath"
	"golang.org/x/image/draw"
)

func checkerboardJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: 15, G: 20, B: 30, A: 255}
			if ((x/8)+(y/8))%2 == 0 {
				c = color.RGBA{R: 245, G: 235, B: 220, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func edgeEnergySq(img image.Image) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	var count int
	for y := range h {
		for x := range w {
			r1, g1, b1, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if x+1 < w {
				r2, g2, b2, _ := img.At(b.Min.X+x+1, b.Min.Y+y).RGBA()
				dr, dg, db := float64(r1>>8)-float64(r2>>8), float64(g1>>8)-float64(g2>>8), float64(b1>>8)-float64(b2>>8)
				sum += dr*dr + dg*dg + db*db
				count += 3
			}
			if y+1 < h {
				r2, g2, b2, _ := img.At(b.Min.X+x, b.Min.Y+y+1).RGBA()
				dr, dg, db := float64(r1>>8)-float64(r2>>8), float64(g1>>8)-float64(g2>>8), float64(b1>>8)-float64(b2>>8)
				sum += dr*dr + dg*dg + db*db
				count += 3
			}
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func countFiles(t *testing.T, root string) int {
	t.Helper()
	n := 0
	if err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			n++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// Property 1 & Property 3: threshold decides sensitivity, blur file exists iff sensitive.
func TestUploadClassificationThresholdAndBlurPresence(t *testing.T) {
	raw := grayJPEG(t, 400, 300)
	rng := rand.New(rand.NewPCG(11, 29))
	for i := range 100 {
		score := rng.Float64()
		threshold := rng.Float64()
		switch i {
		case 0:
			score, threshold = 0.85, 0.85 // equal -> sensitive
		case 1:
			score, threshold = 0.849, 0.85 // below -> not sensitive
		case 2:
			score, threshold = 0.851, 0.85 // above -> sensitive
		}
		wantSensitive := score >= threshold

		root := filepath.Join(t.TempDir(), "uploads")
		storage, err := NewStorage(root)
		if err != nil {
			t.Fatal(err)
		}
		repo := newMemRepo()
		s := NewService(repo, storage, testTickets, nil, fakeClassifier{score: score}, threshold)
		m, err := s.Upload(context.Background(), owner, raw)
		if err != nil {
			t.Fatalf("iter %d: Upload error: %v", i, err)
		}
		if m.Sensitive != wantSensitive {
			t.Fatalf("iter %d (score=%v threshold=%v): Sensitive=%v, want %v", i, score, threshold, m.Sensitive, wantSensitive)
		}
		if _, err := storage.Read(mediapath.Full, m.Key); err != nil {
			t.Fatalf("iter %d: missing full: %v", i, err)
		}
		if _, err := storage.Read(mediapath.Thumb, m.Key); err != nil {
			t.Fatalf("iter %d: missing thumb: %v", i, err)
		}
		_, blurErr := storage.Read(mediapath.Blur, m.Key)
		if wantSensitive && blurErr != nil {
			t.Fatalf("iter %d: expected blur variant, got %v", i, blurErr)
		}
		if !wantSensitive && !errors.Is(blurErr, ErrNotFound) {
			t.Fatalf("iter %d: unexpected blur variant for non-sensitive upload: %v", i, blurErr)
		}
	}
}

// Property 2: classifier failure leaves no files and no Media record, with generic error.
func TestUploadFailsClosedOnClassifierFailure(t *testing.T) {
	raw := grayJPEG(t, 200, 200)
	failures := []fakeClassifier{
		{err: errors.New("dial tcp 127.0.0.1:9000: connect: connection refused")},
		{err: context.DeadlineExceeded},
		{score: -0.1},
		{score: 1.05},
		{score: math.NaN()},
	}
	for i, fc := range failures {
		root := filepath.Join(t.TempDir(), "uploads")
		storage, err := NewStorage(root)
		if err != nil {
			t.Fatal(err)
		}
		repo := newMemRepo()
		s := NewService(repo, storage, testTickets, nil, fc, 0.85)
		_, err = s.Upload(context.Background(), owner, raw)
		if !errors.Is(err, ErrClassifierUnavailable) {
			t.Fatalf("case %d: err = %v, want ErrClassifierUnavailable", i, err)
		}
		if strings.Contains(strings.ToLower(err.Error()), "classif") || strings.Contains(strings.ToLower(err.Error()), "nsfw") {
			t.Fatalf("case %d: error leaks classification wording: %q", i, err.Error())
		}
		if len(repo.rows) != 0 {
			t.Fatalf("case %d: repo rows = %d, want 0", i, len(repo.rows))
		}
		if got := countFiles(t, root); got != 0 {
			t.Fatalf("case %d: wrote %d files, want 0", i, got)
		}
	}

	t.Run("nil classifier fails closed", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "uploads")
		storage, err := NewStorage(root)
		if err != nil {
			t.Fatal(err)
		}
		s := NewService(newMemRepo(), storage, testTickets, nil, nil, 0.85)
		if _, err := s.Upload(context.Background(), owner, raw); !errors.Is(err, ErrClassifierUnavailable) {
			t.Fatalf("err = %v, want ErrClassifierUnavailable", err)
		}
	})
}

// Property 4: Blur variant dimensions <= 320px and edge energy < 10% of sharp thumb.
func TestBlurImageDimensionsAndSmoothness(t *testing.T) {
	rng := rand.New(rand.NewPCG(99, 13))
	for i := range 100 {
		w := 120 + rng.IntN(600)
		h := 120 + rng.IntN(600)
		block := 12 + rng.IntN(20)
		src := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				bx, by := x/block, y/block
				if (bx+by)%2 == 0 {
					src.SetRGBA(x, y, color.RGBA{R: 240, G: 220, B: 200, A: 255})
				} else {
					src.SetRGBA(x, y, color.RGBA{R: 20, G: 30, B: 45, A: 255})
				}
			}
		}
		blurred := BlurImage(src)
		bw, bh := blurred.Bounds().Dx(), blurred.Bounds().Dy()
		if max(bw, bh) > blurMax {
			t.Fatalf("iter %d: blurred size %dx%d exceeds %d", i, bw, bh, blurMax)
		}
		thumb := fit(src, blurMax, draw.CatmullRom)
		if eBlur, eThumb := edgeEnergySq(blurred), edgeEnergySq(thumb); eThumb > 0 && eBlur >= 0.10*eThumb {
			t.Fatalf("iter %d: blur edge energy %.2f not < 10%% of thumb %.2f", i, eBlur, eThumb)
		}
	}

	// Verify JPEG encoding of Blur variant via EncodeBlur differs from Thumb.
	p, err := Process(checkerboardJPEG(t, 640, 480))
	if err != nil {
		t.Fatal(err)
	}
	blurBytes, err := EncodeBlur(p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(blurBytes))
	if err != nil || format != "jpeg" {
		t.Fatalf("blur variant not jpeg: %v %s", err, format)
	}
	if max(cfg.Width, cfg.Height) > blurMax {
		t.Fatalf("blur jpeg %dx%d > %d", cfg.Width, cfg.Height, blurMax)
	}
	if bytes.Equal(blurBytes, p.Thumb) {
		t.Fatal("blur bytes must differ from thumb bytes")
	}
}

func TestSensitiveTicketAccessAndSQLitePersistence(t *testing.T) {
	db := dbtest.Open(t)
	storage, err := NewStorage(filepath.Join(t.TempDir(), "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ownerID := dbtest.Guest(t, db, "asha", 0)
	viewerID := dbtest.Guest(t, db, "ravi", 0)

	s := NewService(NewRepository(db), storage, testTickets, nil, fakeClassifier{score: 0.95}, 0.85)
	m, err := s.Upload(ctx, ownerID, checkerboardJPEG(t, 400, 300))
	if err != nil {
		t.Fatal(err)
	}
	if !m.Sensitive {
		t.Fatal("expected Sensitive = true")
	}
	got, err := s.Get(ctx, m.ID)
	if err != nil || !got.Sensitive {
		t.Fatalf("persisted Sensitive = %v, err = %v", got.Sensitive, err)
	}

	tok := testTickets.ForRoom(m.ID, 55, 1, false, testNow)
	if _, err := s.Open(ctx, Viewer{ID: viewerID, Name: "ravi"}, tok, mediapath.Thumb, testNow); !errors.Is(err, ErrBadVariant) {
		t.Fatalf("thumb of sensitive image = %v, want ErrBadVariant", err)
	}
	if blurred, err := s.Open(ctx, Viewer{ID: viewerID, Name: "ravi"}, tok, mediapath.Blur, testNow); err != nil || blurred.ContentType != "image/jpeg" {
		t.Fatalf("blur of sensitive image: ct=%q err=%v", blurred.ContentType, err)
	}
	if full, err := s.Open(ctx, Viewer{ID: viewerID, Name: "ravi"}, tok, mediapath.Full, testNow); err != nil || full.ContentType != "image/jpeg" {
		t.Fatalf("full reveal of sensitive image: ct=%q err=%v", full.ContentType, err)
	}
	// Property 9: ViewOf keeps identical JSON keys regardless of sensitivity.
	var viewMap map[string]any
	rawJSON, _ := json.Marshal(ViewOf(m))
	if err := json.Unmarshal(rawJSON, &viewMap); err != nil {
		t.Fatal(err)
	}
	if _, leaked := viewMap["sensitive"]; leaked {
		t.Fatalf("upload ViewOf leaked sensitive field: %v", viewMap)
	}
}
