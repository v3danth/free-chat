package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"strings"
	"syscall"
	"time"

	"github.com/v3danth/free-chat/internal/admin"
	"github.com/v3danth/free-chat/internal/anonymizer"
	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/avatar"
	"github.com/v3danth/free-chat/internal/block"
	"github.com/v3danth/free-chat/internal/busy"
	"github.com/v3danth/free-chat/internal/capacity"
	"github.com/v3danth/free-chat/internal/chat"
	"github.com/v3danth/free-chat/internal/clienterrors"
	"github.com/v3danth/free-chat/internal/config"
	"github.com/v3danth/free-chat/internal/database"
	"github.com/v3danth/free-chat/internal/device"
	"github.com/v3danth/free-chat/internal/dictcomp"
	"github.com/v3danth/free-chat/internal/fanout"
	"github.com/v3danth/free-chat/internal/filter"
	"github.com/v3danth/free-chat/internal/geo"
	"github.com/v3danth/free-chat/internal/gifs"
	"github.com/v3danth/free-chat/internal/httpx"
	"github.com/v3danth/free-chat/internal/id"
	"github.com/v3danth/free-chat/internal/janitor"
	"github.com/v3danth/free-chat/internal/karma"
	"github.com/v3danth/free-chat/internal/letters"
	"github.com/v3danth/free-chat/internal/logbatch"
	"github.com/v3danth/free-chat/internal/media"
	"github.com/v3danth/free-chat/internal/mediaticket"
	"github.com/v3danth/free-chat/internal/message"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/pow"
	"github.com/v3danth/free-chat/internal/ratelimit"
	"github.com/v3danth/free-chat/internal/rooms"
	"github.com/v3danth/free-chat/internal/site"
	"github.com/v3danth/free-chat/internal/static"
	"github.com/v3danth/free-chat/internal/switches"
	"github.com/v3danth/free-chat/internal/twostep"
	"github.com/v3danth/free-chat/internal/uievents"
	"github.com/v3danth/free-chat/internal/user"
)

func main() {
	// Log lines wait up to logbatch.FlushEvery and go out in one write
	// (docs/perf/logging.md). Every way out of main flushes first; only a
	// crash or kill -9 can lose the last lines.
	logs := logbatch.New(os.Stderr, logbatch.FlushEvery)
	log.SetOutput(logs)
	err := run()
	if err != nil {
		slog.Error("server failed", "err", err)
	}
	// A log that cannot be written has nowhere to report it.
	_ = logs.Flush()
	if err != nil {
		os.Exit(1)
	}
}

// webServer serves the client bundled for a live site, or module by
// module for development.
func webServer(root string, bundle bool, dictDir, publicURL string) (*static.Server, error) {
	if !bundle {
		return static.New(root, static.WithPublicURL(publicURL)), nil
	}
	s, err := static.NewBundled(root, static.WithPublicURL(publicURL))
	if err != nil {
		return nil, fmt.Errorf("bundle web client: %w", err)
	}
	dicts, err := dictcomp.Open(dictDir, keptBundleFiles)
	if err != nil {
		return nil, err
	}
	s.UseDictionaries(dicts)
	return s, nil
}

// keptBundleFiles is how many past bundle files stay on disk as
// dictionaries: a few releases (an entry and a chunk or two each), so a
// visitor a few deploys behind still gets a delta.
const keptBundleFiles = 8

// photoTicketTTL bounds a revealed profile photo's ticket to a session's
// life; reconnecting mints a fresh one.
const photoTicketTTL = 24 * time.Hour

// run is the composition root: the only place that knows every package and
// the only place with process-level side effects.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	memoryLimit := tuneGC(cfg.GCPercent, cfg.MemoryLimitMB)

	db, err := database.Open(ctx, database.Config{Path: cfg.DatabasePath, MaxConns: cfg.DatabaseConns})
	if err != nil {
		return err
	}
	defer db.Close()
	// Checkpoints stop after everything else that writes, just before the
	// database closes, and leave the log empty. With Litestream copying the
	// log, Litestream checkpoints instead: one of ours between its reads
	// makes it miss log pages and copy the whole database again.
	if !cfg.Litestream {
		ckptCtx, stopCkpt := context.WithCancel(context.Background())
		ckptDone := make(chan struct{})
		go func() { database.RunCheckpoints(ckptCtx, db, time.Second); close(ckptDone) }()
		defer func() { stopCkpt(); <-ckptDone }()
	}

	locator, closeGeo, err := openGeo(cfg.GeoIPPath, "country flags off: GEOIP_DB_PATH not set")
	if err != nil {
		return err
	}
	defer closeGeo()
	// Place rooms use the city database when there is one, else countries.
	places, closeCity, err := openGeo(cfg.GeoIPCityPath, "city rooms off: GEOIP_CITY_PATH not set")
	if err != nil {
		return err
	}
	defer closeCity()
	if cfg.GeoIPCityPath == "" {
		places = locator
	}

	// Repositories.
	users := user.NewRepository(db)
	messages := message.NewRepository(db)
	modStore := moderation.NewRepository(db)
	roomStore := rooms.NewStore(db)
	// Every signed-in request checks IP bans, so they are kept in memory.
	ipBans := moderation.NewBanCache(modStore)
	if err := ipBans.Refresh(ctx); err != nil {
		return fmt.Errorf("load IP bans: %w", err)
	}
	go ipBans.Run(ctx, time.Minute) // the erase's network bans count within a minute (BanCache)
	blocks := block.NewRepository(db)

	storage, err := media.NewStorage(cfg.MediaStoragePath)
	if err != nil {
		return err
	}
	tickets := mediaticket.NewSigner(cfg.JWTSecret, cfg.Retention, photoTicketTTL)
	mediaSvc := media.NewService(media.NewRepository(db), storage, tickets)
	mediaSvc.FitDecodes(memoryLimit) // a 512 MB box must not decode for 384 MB
	if enc := newVoiceEncoder(ctx, cfg.VoiceFFmpeg); enc != nil {
		mediaSvc.SetVoiceEncoder(enc)
	}

	gifLib, err := gifs.New(cfg.GIFProvider, cfg.GIFAPIKey)
	if err != nil {
		return err
	}

	words := filter.NewLive(filter.New(cfg.MessageMaxLength, nil))

	// The message log is written in the background; it gets its own context
	// so it can drain after the HTTP server and sockets are gone.
	writer := message.NewWriter(messages, 10_000)
	writerCtx, stopWriter := context.WithCancel(context.Background())
	go writer.Run(writerCtx)
	defer func() {
		stopWriter()
		<-writer.Done()
	}()

	// Last-seen times are written in batches, drained after the sockets close.
	lastSeen := user.NewLastSeen(users)
	seenCtx, stopSeen := context.WithCancel(context.Background())
	go lastSeen.Run(seenCtx, 5*time.Second)
	defer func() {
		stopSeen()
		<-lastSeen.Done()
	}()

	letterStore := letters.NewStore(db)
	hub, err := newHub(ctx, cfg, roomStore, messages, writer, mediaSvc, tickets, users, lastSeen, blocks, words, letterStore)
	if err != nil {
		return err
	}
	go hub.RunPresence(ctx)
	go letters.Run(ctx, letterStore, hub, time.Minute)
	// The hub knows who is online, which decides when a guest name is free.
	board, err := switches.Load(ctx, db)
	if err != nil {
		return err
	}
	twoStep := twostep.NewService(db, cfg.JWTSecret)
	guards := entryGuards(ctx, cfg)
	guards.TwoStep, guards.StaffTwoStep, guards.Switches = twoStep, cfg.StaffTwoStep, board
	netWatch := moderation.NewNetworkWatch(db)
	guards.Watched = netWatch.IsWatched
	authSvc := auth.NewService(users, auth.NewTokens(cfg.JWTSecret), ipBans, hub, locator, words, guards, cfg.JWTSecret)
	authSvc.Accounts = janitor.Accounts{Store: janitor.NewSQLiteStore(db, authSvc.HashEmail), Files: mediaSvc, Live: hub}
	authSvc.EmailBans = modStore
	authSvc.KeepDeleted = cfg.KeepDeleted
	devices := device.NewRepository(db)
	karmaStore := karma.NewStore(db)
	karmaRec := karma.NewRecorder(karmaStore)
	go karmaRec.Run(ctx)
	hub.Karma = karmaRec // set before the server starts, like CheckDevice
	hub.Choices = rooms.NewChoiceStore(db)
	hub.KarmaTimeUnit = cfg.KarmaTimeUnit
	localPlace, err := geo.ParseLocalPlace(cfg.DevPlace)
	if err != nil {
		return fmt.Errorf("DEV_PLACE: %w", err)
	}
	hub.Place, hub.PlaceRooms = geo.WithLocalPlace(localPlace, places.Place), roomStore
	go hub.RunPlaceSweep(ctx, time.Minute)
	go hub.RunEndedSweep(ctx, 10*time.Minute)
	// Checked every 5 minutes, sampled once an hour (internal/busy).
	go busy.Run(ctx, busy.NewStore(db), hub, 5*time.Minute)

	modSvc := moderation.NewService(moderation.Deps{
		Store: ipBans, Users: users, Messages: messages, Writer: writer, Images: mediaSvc,
		Live: hub, Filter: words, MaxLength: cfg.MessageMaxLength, AutoHide: cfg.ReportAutoHideThreshold,
		Devices: devices, Letters: letterStore, Karma: karmaRec, Scores: karmaStore, Staff: authSvc,
		Networks: netWatch,
	})
	// Set before the server starts, so before any socket connects.
	deviceLog := device.NewRecorder(devices)
	go deviceLog.Run(ctx, 5*time.Second)
	hub.CheckDevice = checkDevice(deviceLog, modSvc, authSvc.HashIP)
	hub.Watched = netWatch.IsWatched
	if err := modSvc.ReloadWords(ctx); err != nil {
		return fmt.Errorf("load banned words: %w", err)
	}

	if cfg.AdminEmail != "" {
		if err := authSvc.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword, cfg.AdminName); err != nil {
			return fmt.Errorf("bootstrap admin: %w", err)
		}
	}

	ipOf := httpx.NewIPResolver(cfg.BehindProxy, cfg.TrustedProxies)
	mux := http.NewServeMux()
	if err := site.Routes(mux, site.Config{
		PublicURL: cfg.PublicURL, Operator: cfg.SiteOperator, Contact: cfg.SiteContact,
		Jurisdiction: cfg.SiteJurisdiction, Retention: cfg.Retention, KeepDeleted: cfg.KeepDeleted,
	}); err != nil {
		return err
	}
	web, err := webServer("./web", cfg.BundleWeb, filepath.Join(filepath.Dir(cfg.DatabasePath), "bundles"), cfg.PublicURL)
	if err != nil {
		return err
	}
	mux.Handle("GET /vendor/mediapipe/{file...}", static.Vendor(cfg.MediaPipeDir))
	mux.Handle("GET /", web)
	mux.HandleFunc("GET /healthz", healthCheck(db))
	mux.HandleFunc("GET /faces", site.FacesPage("./web", cfg.PublicURL))
	avatar.Routes(mux)
	auth.Routes(mux, authSvc, ipOf)
	auth.AccountRoutes(mux, authSvc, ipOf)
	media.Routes(mux, mediaSvc, authSvc, ipOf, media.RoutesConfig{
		MaxUpload: cfg.MediaMaxUploadSize, Views: hub, Audit: auditImageOpen(modStore), Switches: board,
	})
	twostep.Routes(mux, twoStep, authSvc, ipOf, authSvc.EndSessions)
	gifs.Routes(mux, gifLib, mediaSvc, authSvc, ipOf, cfg.MediaMaxUploadSize)
	chat.Routes(mux, hub, authSvc, users, ipOf)
	moderation.Routes(mux, modSvc, authSvc, ipOf)
	// The capacity monitor compares the room with the soak-test limit and
	// watches the same failure rate the test does.
	sample := capacitySample(hub)
	monitor := capacity.New(cfg.CapacityUsers, sample)
	go monitor.Run(ctx, 10*time.Second)
	if cfg.MetricsAddr != "" {
		go serveMetrics(cfg.MetricsAddr, monitor, sample, safetyMetrics(db, authSvc))
	}
	adminSvc := admin.NewService(db, hub, users, authSvc, modStore, monitor, roomStore)
	// Page errors and taps are rate limited per network, by a hash of the
	// IP; neither keeps the IP.
	networkKey := func(r *http.Request) uint64 { return binary.BigEndian.Uint64(authSvc.HashIP(ipOf(r))) }
	pageErrors, taps := clienterrors.NewCounter(), uievents.NewCounter()
	clienterrors.Routes(mux, pageErrors, networkKey)
	uievents.Routes(mux, taps, networkKey)
	adminSvc.Board, adminSvc.TwoStep, adminSvc.SignOut = board, twoStep, authSvc.EndSessions
	adminSvc.PageErrors, adminSvc.Taps = pageErrors.Top, taps.Last24h
	admin.Routes(mux, adminSvc, authSvc, ipOf)

	go janitor.Run(ctx, janitor.NewSQLiteStore(db, authSvc.HashEmail), mediaSvc, hub, janitor.Config{
		Retention: cfg.Retention, Interval: cfg.JanitorInterval, KeepDeleted: cfg.KeepDeleted,
	})

	if cfg.PprofAddr != "" {
		go serveProfiler(cfg.PprofAddr)
	}

	sameSiteWrites := httpx.RefuseCrossSiteWrites(cfg.PublicURL)
	secured := httpx.SecurityHeaders(httpx.ContentSecurityPolicy(cfg.PublicURL), strings.HasPrefix(cfg.PublicURL, "https://"))
	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.ServerHost, cfg.ServerPort),
		Handler:           secured(sameSiteWrites(siteHandler(cfg, mux))),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second, // large uploads on slow links
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	server.RegisterOnShutdown(hub.Close) // hijacked WebSockets are not closed by Shutdown

	listener, err := httpx.Listen(ctx, server.Addr, cfg.ListenDeferAccept)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", server.Addr, err)
	}
	serveErr := make(chan error, 1)
	go func() {
		slog.Info("server running", "addr", server.Addr)
		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	slog.Info("server stopped")
	return nil
}

// fanoutModes maps SEND_MODE to the shared sender's mode.
var fanoutModes = map[string]fanout.Mode{"auto": fanout.Auto, "ring": fanout.Ring, "writes": fanout.Writes}

// newHub loads the live rooms and their recent messages once, so joining a
// room is served from memory.
func newHub(ctx context.Context, cfg config.Config, roomStore *rooms.SQLiteStore, messages *message.SQLiteRepository, writer *message.Writer,
	mediaSvc *media.Service, tickets *mediaticket.Signer, users *user.SQLiteRepository, lastSeen *user.LastSeen, blocks *block.SQLiteRepository, words *filter.Live,
	letterStore *letters.SQLiteStore,
) (*chat.Hub, error) {
	live, err := roomStore.Live(ctx)
	if err != nil {
		return nil, fmt.Errorf("load rooms: %w", err)
	}
	recent := make(map[uint64][]message.Entry, len(live))
	for _, r := range live {
		if recent[r.ID], err = messages.Recent(ctx, r.ID, cfg.MessageHistoryLimit); err != nil {
			return nil, fmt.Errorf("load history for room %d: %w", r.ID, err)
		}
	}
	return chat.NewHub(chat.Deps{
		Writer: writer, IDs: &id.Generator{}, Media: mediaSvc, Users: lastSeen, Mutes: users, Blocks: blocks,
		Limiter:       ratelimit.New(ratelimit.Config{Rate: cfg.MessageRateLimit, Window: cfg.MessageRateWindow}),
		BurstLimiter:  ratelimit.New(ratelimit.Config{Rate: cfg.MessageBurstLimit, Window: cfg.MessageBurstWindow}),
		KnockLimiter:  ratelimit.New(ratelimit.Config{Rate: cfg.KnockRateLimit, Window: cfg.KnockRateWindow}),
		Filter:        words,
		HistoryLimit:  cfg.MessageHistoryLimit,
		Letters:       letterStore,
		LetterDelay:   cfg.LetterDelay,
		RejoinGrace:   cfg.RejoinGrace,
		NameHoldAfter: cfg.NameHoldAfter,
		KeepDeleted:   cfg.KeepDeleted,
		CallICE:       callICE(cfg),
		DirectOver:    cfg.DirectChatsOver,
		Fanout:        cfg.SendMode != "goroutines",
		FanoutMode:    fanoutModes[cfg.SendMode],
		EpollReads:    cfg.EpollReads,
		Sockets: chat.SocketTuning{
			SendBuffer: cfg.SocketSendBuffer, RecvBuffer: cfg.SocketRecvBuffer,
			NotsentLowat: cfg.SocketNotsentLowat, NoKeepAlive: !cfg.SocketKeepAlive,
			Nagle: cfg.SocketNagle,
		},
		SenderCores: senderCores(cfg.SenderCore),
		Tickets:     tickets,
		// A second is quick enough to see someone arrive, and long enough
		// that a crowd joining at once costs each listener one write.
		PresenceEvery: time.Second,
	}, live, recent), nil
}

// siteHandler is the mux, wrapped for a staging server so search engines
// never index it.
func siteHandler(cfg config.Config, mux http.Handler) http.Handler {
	if cfg.Staging {
		return httpx.NoIndex(mux)
	}
	return mux
}

// entryGuards builds the checks every visitor passes on the way in. The
// anonymizer lists load from disk at once, so a restart blocks from its
// first request, then refresh in the background.
func entryGuards(ctx context.Context, cfg config.Config) auth.Guards {
	g := auth.Guards{EmailDomains: auth.NewEmailDomains(cfg.ExtraEmailDomains), CalmSignups: cfg.CalmSignups, NetworkSignups: cfg.NetworkSignups, BlockAutomated: cfg.BlockAutomated}
	if cfg.PowDifficulty > 0 {
		key := sha256.Sum256([]byte("pow:" + cfg.JWTSecret))
		g.Proofs = pow.NewIssuer(key[:], cfg.PowDifficulty, 10*time.Minute)
	}
	if cfg.BlockAnonymizers {
		guard := anonymizer.NewGuard(cfg.AnonymizerDir, anonymizer.Sources)
		if err := guard.Load(); err != nil {
			slog.Warn("anonymizer lists not loaded", "err", err)
		}
		go guard.Run(ctx, &http.Client{Timeout: 3 * time.Minute}, 24*time.Hour)
		g.Anonymizers = guard
	}
	return g
}

// checkDevice runs before a socket is accepted. A browser on the banned
// list (the same browser, or a similar device on the same network) gets
// its account banned at once, with no moderator: moderation is meant to be
// hands-off. Otherwise the signals are recorded off the connect path. A
// failed check lets the person in and is logged: a database hiccup must
// not lock everyone out.
func checkDevice(devices *device.Recorder, mod *moderation.Service, hash device.Hasher) func(context.Context, user.User, string, string, string) bool {
	return func(ctx context.Context, u user.User, id, print, parts string) bool {
		signals := device.ParseSignals(hash, id, print)
		maps.Copy(signals, device.ParseParts(hash, parts))
		if len(signals) == 0 {
			return false
		}
		banned, err := mod.AutoBan(ctx, u, signals)
		if err != nil {
			slog.Warn("device check", "user", u.ID, "err", err)
		}
		if banned {
			slog.Info("banned automatically by device", "user", u.ID)
			return true
		}
		devices.Seen(u.ID, signals, time.Now())
		return false
	}
}

// newVoiceEncoder is ffmpeg for voice notes, or nil (stored as recorded)
// when it is missing or does not work here (Render has none).
func newVoiceEncoder(ctx context.Context, bin string) media.VoiceEncoder {
	f, err := media.NewFFmpeg(ctx, bin)
	if err != nil {
		slog.Warn("voice notes stored as recorded: ffmpeg not usable", "err", err)
		return nil
	}
	slog.Info("voice notes re-encoded with ffmpeg")
	return f
}

// auditImageOpen records staff opening someone else's image, so looking
// at a private photo or an original behind a blurred one is never silent.
func auditImageOpen(store *moderation.SQLiteRepository) media.AuditFunc {
	return func(ctx context.Context, actor uint64, m media.Media) error {
		slog.Info("staff opened image", "actor", actor, "media", m.ID, "owner", m.OwnerID)
		return store.Log(ctx, moderation.Action{
			ActorID: actor, Action: moderation.ActViewMedia, TargetUserID: m.OwnerID, TargetID: m.ID,
			Detail: "opened image",
		})
	}
}

func openGeo(path, offNote string) (geo.Locator, func(), error) {
	if path == "" {
		slog.Info(offNote)
		return geo.None{}, func() {}, nil
	}
	db, err := geo.Open(path)
	// A missing file turns the feature off rather than stopping the site:
	// a host that never ran `make geoip` (Render did not) still serves
	// everyone, just without flags. A damaged file is still an error.
	if errors.Is(err, fs.ErrNotExist) {
		slog.Warn(offNote, "missing", path)
		return geo.None{}, func() {}, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open geoip database: %w", err)
	}
	return db, func() { _ = db.Close() }, nil
}

// capacitySample counts requests and failures the way the soak test does:
// a request is a connection attempt or a line; a failure is a failed
// connection, a listener dropped for falling behind, or a line the
// database writer had to drop.
func capacitySample(hub *chat.Hub) func() capacity.Sample {
	return func() capacity.Sample {
		c := hub.Counts()
		return capacity.Sample{Online: c.Online,
			Requests: c.Connects + c.UpgradeFailures + c.Lines,
			Failures: c.UpgradeFailures + c.SlowDrops + c.StoreDrops}
	}
}

// healthCheck answers an uptime monitor: 200 while the database answers,
// 503 when it does not, so a monitor notices a stuck database as well as
// a stopped process.
func healthCheck(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		if err := db.PingContext(ctx); err != nil {
			slog.Warn("health check failed", "err", err)
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	}
}

// serveMetrics serves /metrics for a scraper on the same machine.
func serveMetrics(addr string, monitor *capacity.Monitor, sample func() capacity.Sample, more func(context.Context, io.Writer) error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		err := monitor.WriteMetrics(w, sample())
		if err == nil {
			err = more(r.Context(), w)
		}
		if err != nil {
			slog.Warn("write metrics", "err", err)
		}
	})
	slog.Info("metrics listening", "addr", addr)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("metrics stopped", "err", err)
	}
}

// senderCores is the one core the sender's thread is held to, or none for
// a negative core.
func senderCores(core int) []int {
	if core < 0 {
		return nil
	}
	return []int{core}
}

// safetyMetrics writes the numbers deploy/watch.sh alerts on besides
// capacity: a sign-up surge, the report queue and memory, and after them
// the garbage collector's counts. Read once a scrape (watch.sh: once a
// minute); the report count uses the queue index.
func safetyMetrics(db *sql.DB, authSvc *auth.Service) func(context.Context, io.Writer) error {
	mem := []metrics.Sample{{Name: "/memory/classes/total:bytes"}}
	return func(ctx context.Context, w io.Writer) error {
		var open int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE status = 'open'`).Scan(&open); err != nil {
			return fmt.Errorf("count open reports: %w", err)
		}
		metrics.Read(mem)
		_, err := fmt.Fprintf(w, `# HELP drift_signup_surge_bits Extra proof-of-work bits from a sign-up surge; above 0 is a surge.
# TYPE drift_signup_surge_bits gauge
drift_signup_surge_bits %d
# HELP drift_open_reports Reports waiting for a moderator.
# TYPE drift_open_reports gauge
drift_open_reports %d
# HELP drift_memory_bytes Memory the Go runtime holds from the system.
# TYPE drift_memory_bytes gauge
drift_memory_bytes %d
`, authSvc.SurgeBits(time.Now()), open, mem[0].Value.Uint64())
		if err != nil {
			return err
		}
		return writeCollectorMetrics(w, readCollector())
	}
}

// mutexProfileFraction samples one contended lock in this many, and
// blockProfileRateNs one blocking event per this many nanoseconds spent
// blocked: enough to see a hot lock without slowing the server.
const (
	mutexProfileFraction = 100
	blockProfileRateNs   = 10_000
)

// serveProfiler exposes Go's profiler on its own loopback listener, apart
// from the public mux, so profiling can never be reached from outside.
// It also turns on the lock profiles (/debug/pprof/mutex and /block),
// which are off by default: they show whether goroutines wait on the
// hub's lock. They cost a little on every contended lock, so they run
// only on a server started with PPROF_ADDR.
func serveProfiler(addr string) {
	runtime.SetMutexProfileFraction(mutexProfileFraction)
	runtime.SetBlockProfileRate(blockProfileRateNs)
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	slog.Info("profiler listening", "addr", addr)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("profiler stopped", "err", err)
	}
}

// callICE is the list hello sends the page, or nil when calls are off,
// so the page shows no call button. TURN entries carry the relay's
// sign-in; STUN needs none.
func callICE(cfg config.Config) []chat.ICEServer {
	if !cfg.Calls {
		return nil
	}
	out := make([]chat.ICEServer, 0, len(cfg.CallICEServers))
	for _, u := range cfg.CallICEServers {
		s := chat.ICEServer{URLs: u}
		if !strings.HasPrefix(u, "stun:") {
			s.Username, s.Credential = cfg.CallTURNUser, cfg.CallTURNCredential
		}
		out = append(out, s)
	}
	return out
}
