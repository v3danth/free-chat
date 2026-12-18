package gifs

import (
	"net/http"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/ratelimit"
)

var errSearchRate = apperr.New(apperr.RateLimited, "too many searches, slow down a little")

// audienceOf reads who a picker request is for: "room=1" is the picker
// opened from a room's message box, anything else a private chat.
func audienceOf(forRoom bool) Audience {
	if forRoom {
		return Room
	}
	return Private
}

// Routes serves the picker. Imports spend the same upload allowance as
// photos, so a GIF costs exactly what an upload costs.
func Routes(mux *http.ServeMux, lib *Library, images *media.Service, authSvc *auth.Service, ipOf httpx.IPResolver, maxUpload int64) {
	searches := ratelimit.New(ratelimit.Config{Rate: 60, Window: time.Minute})

	mux.Handle("GET /gifs", authSvc.RequireBearer(ipOf, func(w http.ResponseWriter, r *http.Request, id auth.Identity) {
		if !id.Role.Unlimited() && !searches.Allow(id.UserID) {
			httpx.Error(w, errSearchRate)
			return
		}
		page, err := lib.Search(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("next"), audienceOf(r.URL.Query().Get("room") == "1"))
		httpx.Reply(w, http.StatusOK, page, err)
	}))

	mux.Handle("POST /gifs/import", authSvc.RequireBearer(ipOf, func(w http.ResponseWriter, r *http.Request, id auth.Identity) {
		in, err := httpx.DecodeJSON[struct {
			ID string `json:"id"`
			// Room asks for a GIF a room may show (see Audience).
			Room bool `json:"room"`
		}](w, r)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		if lib == nil {
			httpx.Error(w, ErrDisabled)
			return
		}
		if !id.Role.Unlimited() {
			if err := images.AdmitGIF(id.UserID); err != nil {
				httpx.Error(w, err)
				return
			}
		}
		raw, err := lib.Fetch(r.Context(), in.ID, maxUpload, audienceOf(in.Room))
		if err != nil {
			httpx.Error(w, err)
			return
		}
		m, err := images.ImportGIF(r.Context(), id.UserID, raw, in.Room)
		httpx.Reply(w, http.StatusCreated, media.ViewOf(m), err)
	}))
}
