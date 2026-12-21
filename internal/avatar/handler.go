package avatar

import (
	"net/http"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/httpx"
)

const maxNameBytes = 128

var (
	errName   = apperr.New(apperr.Invalid, "name must be at most 128 bytes")
	errGender = apperr.New(apperr.Invalid, "gender must be female, male, non-binary, femboy, couple, other, unset or flag-<flag>")
)

// Routes serves faces. Faces are pure functions of the path, so they
// are cacheable forever.
//
//	GET /avatar/v3/{gender}/{name}             a masked face, SVG
func Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /avatar/"+VersionV3+"/{gender}/{name}", serveFace)
}

// faces holds drawn faces; see renderCache.
var faces = newRenderCache(renderBudget)

func serveFace(w http.ResponseWriter, r *http.Request) {
	name, err := nameOf(r)
	gender := r.PathValue("gender")
	if err == nil && GenderKey(gender) != gender {
		err = errGender
	}
	if err != nil {
		httpx.Error(w, err)
		return
	}
	key := VersionV3 + "|" + gender + "|" + name
	p, _ := faces.payload(key, func() (httpx.Payload, error) {
		return httpx.NewPayload("image/svg+xml", FaceSVG(For3(name, gender))), nil
	})
	cacheForever(w)
	p.Serve(w, r)
}

func nameOf(r *http.Request) (string, error) {
	name := r.PathValue("name")
	if len(name) > maxNameBytes {
		return "", errName
	}
	return name, nil
}

func cacheForever(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}
