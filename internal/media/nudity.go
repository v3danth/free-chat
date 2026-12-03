package media

import "context"

// NudityDetector is the threshold-applied view over an NSFW classifier.
// Upload runs classification via classifier.Client (failing closed on error),
// persists Sensitive on the Media record, generates a Blur variant, and gates
// thumbnails so the web client shows a blurred warning until the viewer taps.
type NudityDetector interface {
	IsNude(ctx context.Context, jpeg []byte) (bool, error)
}
