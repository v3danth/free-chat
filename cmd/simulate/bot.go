package main

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/botclient"
)

type config struct {
	server string
	// ownAddresses signs each guest up from its own made-up address.
	ownAddresses bool
	target       string
	pace         time.Duration
	// good and bad split the image corpus; every bot shares them read-only.
	good, bad []sample
	// runTag makes member emails unique to this run, so a second run never
	// collides with accounts whose passwords the first run threw away.
	runTag string
}

// bot is the I/O edge around the pure choices in decide.go: it owns the
// socket, the timers and the dice. One goroutine runs it, so its world
// needs no lock.
type bot struct {
	cfg  config
	mind mind
	// voice is the model that writes this bot's private lines, nil for a
	// bot with fixed lines; lead is what it reads before each talk.
	voice  *voice
	lead   []turn
	name   string
	token  string
	tally  *tally
	rng    *rand.Rand
	conn   *websocket.Conn
	stop   chan struct{} // closed to retire the current connection's reader
	frames chan frame
	due    chan move
	// composed carries the model's lines back to the loop; nil for a
	// scripted bot, which never asks for one.
	composed chan composed
	w        world
	// uploaded maps a sample's name to its media id: a person resends a
	// photo they already uploaded, and uploads are limited to 20 per 10
	// minutes.
	uploaded          map[string]uint64
	nextGood, nextBad int
}

// mind is how a bot chooses: its answer to a server frame and its own move
// when nothing asks for one. Scripted bots and the voiced one share the
// runner and differ only here.
type mind struct {
	react      func(w world, f frame, roll int, now time.Time) (world, []move)
	initiative func(w world, target string, roll int, now time.Time) (world, []move)
}

var scripted = mind{react: react, initiative: initiative}

// part is one bot's place in a run: who it is, how it chooses, the model
// that writes its private lines (nil for fixed lines), and its profile
// photo's number in the corpus (below zero for a guest).
type part struct {
	persona persona
	mind    mind
	voice   *voice
	photo   int
}

// newBot signs pt's persona up and connects. A member (photo >= 0) also
// sets its profile photo, so it shows after "get closer".
func newBot(ctx context.Context, cfg config, pt part, t *tally, seed uint64) (*bot, error) {
	p, photo := pt.persona, pt.photo
	b := &bot{cfg: cfg, mind: pt.mind, voice: pt.voice, lead: modelLead(p), name: p.Name, tally: t, due: make(chan move, 16), composed: make(chan composed, 4), uploaded: map[string]uint64{},
		rng: rand.New(rand.NewPCG(seed, uint64(time.Now().UnixNano()))),
		// Each bot starts its cycles somewhere else, so a short run with
		// a few bots still covers every sample.
		nextGood: int(seed) * 5, nextBad: int(seed)}
	var err error
	if photo < 0 {
		b.token, err = botclient.SignUpFrom(ctx, cfg.server, guestAddress(cfg, seed), p.Guest)
	} else {
		b.token, err = signUpMember(ctx, cfg.server, memberEmail(p.Name, cfg.runTag), p.Guest)
	}
	if err != nil {
		return nil, err
	}
	if photo >= 0 {
		b.setProfilePhoto(ctx, profilePhoto(cfg.good, photo))
	}
	if err := b.connectWithRetry(ctx); err != nil {
		return nil, err
	}
	slog.Info("bot joined", "bot", b.name, "member", photo >= 0, "model", pt.voice.name())
	return b, nil
}

// guestAddress is the address guest number seed signs up from: a made-up
// private one of its own, or none, which leaves the real one.
func guestAddress(cfg config, seed uint64) string {
	if !cfg.ownAddresses {
		return ""
	}
	return "10.77." + strconv.FormatUint(seed%250+1, 10) + ".7"
}

// signUpMember joins as a member, then signs in as the web app does after
// joining. The password lives only in this call: nobody signs in as a bot
// again.
func signUpMember(ctx context.Context, server, email string, g botclient.Guest) (string, error) {
	password := cryptorand.Text()
	if err := botclient.Register(ctx, server, botclient.Member{Guest: g, Email: email, Password: password}); err != nil {
		return "", err
	}
	return botclient.Login(ctx, server, email, password)
}

// setProfilePhoto uploads s and makes it the bot's photo. A failure is
// tallied, not fatal: the bot still chats, showing its face.
func (b *bot) setProfilePhoto(ctx context.Context, s sample) {
	id, ok := b.mediaFor(ctx, s)
	if !ok {
		return
	}
	if err := botclient.SetPhoto(ctx, b.cfg.server, b.token, id); err != nil {
		b.tally.add("profile photo refused")
		slog.Warn("server refused a profile photo", "bot", b.name, "sample", s.Name, "err", err)
		return
	}
	b.tally.add("profile photo set")
	slog.Info("profile photo set", "bot", b.name, "sample", s.Name, "media", id)
}

// connectWithRetry connects, retrying with growing waits until it works or
// ctx ends, so a server restart does not end the run.
func (b *bot) connectWithRetry(ctx context.Context) error {
	for attempt := 0; ; attempt++ {
		err := b.connect(ctx)
		if err == nil {
			return nil
		}
		b.tally.add("reconnect retry")
		slog.Debug("bot connect failed", "bot", b.name, "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return err
		case <-time.After(reconnectDelay(attempt, b.rng.IntN(100))):
		}
	}
}

// connect opens a fresh socket and starts its reader; the old one, if any,
// is retired first, as a browser reload does.
func (b *bot) connect(ctx context.Context) error {
	b.retire()
	addr, err := botclient.SocketURL(b.cfg.server, b.token)
	if err != nil {
		return err
	}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(dialCtx, addr, nil)
	if err != nil {
		return fmt.Errorf("connect %s: %w", b.name, err)
	}
	b.conn, b.stop, b.frames = conn, make(chan struct{}), make(chan frame, 32)
	go read(conn, b.frames, b.stop)
	return nil
}

func (b *bot) retire() {
	if b.conn == nil {
		return
	}
	close(b.stop)
	_ = b.conn.Close()
	b.conn = nil
}

func read(conn *websocket.Conn, out chan<- frame, stop <-chan struct{}) {
	defer close(out)
	for {
		raw, err := botclient.ReadFrames(conn)
		if err != nil {
			return
		}
		for _, r := range raw {
			var f frame
			if json.Unmarshal(r, &f) != nil {
				continue
			}
			select {
			case out <- f:
			case <-stop:
				return
			}
		}
	}
}

// leave logs the bot out when its run ends, as a person pressing Leave
// does. A bot that only closed its socket after a visit of NAME_HOLD_AFTER
// or more would have its name held for REJOIN_GRACE, and a run started
// within it could not sign up that persona. The run's ctx is over by now,
// so the request gets its own.
func (b *bot) leave(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := botclient.Logout(ctx, b.cfg.server, b.token); err != nil {
		slog.Warn("bot could not log out", "bot", b.name, "err", err)
	}
}

func (b *bot) run(ctx context.Context) {
	defer b.retire()
	defer b.leave(ctx) // runs before retire: the server sees a Leave, not a drop
	next := time.NewTimer(b.gap())
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case f, ok := <-b.frames:
			if !ok {
				b.tally.add("dropped by server")
				if err := b.connectWithRetry(ctx); err != nil {
					if ctx.Err() == nil {
						slog.Warn("bot gave up", "bot", b.name, "err", err)
					}
					return
				}
				continue
			}
			var moves []move
			b.w, moves = b.mind.react(b.w, f, b.rng.IntN(100), time.Now())
			b.schedule(ctx, moves)
		case m := <-b.due:
			b.apply(ctx, m)
		case c := <-b.composed:
			var moves []move
			b.w, moves = sendComposed(b.w, c, time.Now())
			b.schedule(ctx, moves)
		case <-next.C:
			var moves []move
			b.w, moves = b.mind.initiative(b.w, b.cfg.target, b.rng.IntN(100), time.Now())
			b.schedule(ctx, moves)
			next.Reset(b.gap())
		}
	}
}

// gap spreads a bot's own moves around the configured pace.
func (b *bot) gap() time.Duration {
	return b.cfg.pace/2 + time.Duration(b.rng.Int64N(int64(b.cfg.pace)))
}

func (b *bot) schedule(ctx context.Context, moves []move) {
	for _, m := range moves {
		if m.Delay == 0 {
			b.apply(ctx, m)
			continue
		}
		time.AfterFunc(m.Delay, func() {
			select {
			case b.due <- m:
			case <-ctx.Done():
			}
		})
	}
}

func (b *bot) apply(ctx context.Context, m move) {
	if m.Tally != "" {
		b.tally.add(m.Tally)
		if strings.HasPrefix(m.Tally, "refused") {
			slog.Warn("server refused a bot", "bot", b.name, "why", m.Tally)
		} else {
			slog.Debug("bot move", "bot", b.name, "move", m.Tally)
		}
	}
	switch {
	case m.Compose != 0:
		b.compose(ctx, composed{to: m.Compose}, b.w.Chats[m.Compose].Talk)
	case m.Draft != nil:
		b.compose(ctx, composed{draft: m.Draft}, m.Draft.talk())
	case m.Report != nil:
		if err := botclient.SendReport(ctx, b.cfg.server, b.token, *m.Report); err != nil {
			b.tally.add("report refused")
			slog.Warn("server refused a report", "bot", b.name, "err", err)
		}
	case m.Reload:
		b.reconnectAfter(ctx, 0)
	case m.Leave:
		b.reconnectAfter(ctx, 10*time.Second+time.Duration(b.rng.Int64N(int64(10*time.Second))))
	case m.Picture != nil && m.Picture.Bad:
		b.uploadBad(ctx)
	case m.Picture != nil:
		if id, ok := b.mediaFor(ctx, b.nextGoodSample()); ok {
			b.write(pictureFrame(*m.Picture, id))
		}
	case m.Frame != nil:
		b.write(m.Frame)
	}
}

// compose asks the model for the line that follows talk and hands it, in
// answer, back to the bot's own loop. The model takes seconds, so it runs
// beside the loop; a failure comes back as no line, and the bot stays
// quiet.
func (b *bot) compose(ctx context.Context, answer composed, talk []turn) {
	if len(talk) == 0 { // the chat ended while the bot read
		return
	}
	go func() {
		line, err := b.voice.reply(ctx, b.lead, talk)
		answer.line = line
		if err != nil && ctx.Err() == nil {
			b.tally.add("model failed")
			slog.Warn("model wrote no line", "bot", b.name, "err", err)
		}
		select {
		case b.composed <- answer:
		case <-ctx.Done():
		}
	}()
}

func (b *bot) write(frame map[string]any) {
	if b.conn == nil {
		return
	}
	if err := b.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return
	}
	if err := botclient.Send(b.conn, frame); err != nil {
		slog.Warn("bot write failed", "bot", b.name, "err", err)
	}
}

// nextGoodSample cycles through the images the server takes, so a long
// run shows every type and size.
func (b *bot) nextGoodSample() sample {
	s := b.cfg.good[b.nextGood%len(b.cfg.good)]
	b.nextGood++
	return s
}

// mediaFor is the media id for s, uploading it the first time.
func (b *bot) mediaFor(ctx context.Context, s sample) (uint64, bool) {
	if id, ok := b.uploaded[s.Name]; ok {
		return id, true
	}
	up, err := botclient.UploadImage(ctx, b.cfg.server, b.token, s.Name, s.ContentType, s.Data)
	if err != nil {
		b.tally.add("upload failed: " + statusOf(err))
		slog.Warn("server refused a good image", "bot", b.name, "sample", s.Name, "err", err)
		return 0, false
	}
	b.uploaded[s.Name] = up.ID
	b.tally.add("image uploaded")
	return up.ID, true
}

// uploadBad sends the next file the server must refuse, and tallies
// whether it said no with the status expected.
func (b *bot) uploadBad(ctx context.Context) {
	s := b.cfg.bad[b.nextBad%len(b.cfg.bad)]
	b.nextBad++
	_, err := botclient.UploadImage(ctx, b.cfg.server, b.token, s.Name, s.ContentType, s.Data)
	got := statusOf(err)
	b.tally.add("bad upload " + s.Name + ": " + got)
	if got != strconv.Itoa(s.Want) && got != strconv.Itoa(http.StatusTooManyRequests) {
		slog.Warn("bad image got the wrong answer", "bot", b.name, "sample", s.Name, "want", s.Want, "got", got, "err", err)
	}
}

// statusOf names an upload's outcome for the tally: the HTTP status, or
// "201" for success and "network" when no answer came.
func statusOf(err error) string {
	if err == nil {
		return strconv.Itoa(http.StatusCreated)
	}
	if he, ok := errors.AsType[*botclient.HTTPError](err); ok {
		return strconv.Itoa(he.Status)
	}
	return "network"
}

// reconnectAfter drops the socket and comes back after away: zero is a
// page reload, longer is someone stepping out and returning.
func (b *bot) reconnectAfter(ctx context.Context, away time.Duration) {
	b.retire()
	select {
	case <-ctx.Done():
		return
	case <-time.After(away):
	}
	if err := b.connectWithRetry(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("bot could not come back", "bot", b.name, "err", err)
	}
}
