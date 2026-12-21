-- Drift: the whole database (SQLite).
-- The server loads this into an empty database file when it starts
-- (database.Open), then sets PRAGMA user_version so it never loads it twice.
--
-- Notes
--   * Guests come for one visit. Only member names must be unique.
--   * Names compare ignoring case, accents and look-alike letters ("Bill"
--     and "BiII", "Nova" and "N0va"). SQLite cannot do that, so the app
--     stores user.NameKey(name) in name_key and every lookup by name uses
--     it. The hub uses the same function in memory.
--   * Messages and letters get time-ordered ids from the app (internal/id).
--     So the server can send a message before its row is saved, and old
--     rows are deleted by id range.
--   * Every time is UTC text, 'YYYY-MM-DD HH:MM:SS' (the format of
--     CURRENT_TIMESTAMP). The app writes times with database.Time, so text
--     order is time order.
--   * Booleans are 0 and 1. JSON columns are TEXT.

CREATE TABLE users (
    id             INTEGER PRIMARY KEY,
    kind           TEXT NOT NULL CHECK (kind IN ('guest', 'member')),
    role           TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'moderator', 'admin')),
    name           TEXT NOT NULL CHECK (length(name) <= 32),
    name_key       TEXT NOT NULL,
    gender         TEXT NOT NULL CHECK (gender IN ('male', 'female', 'non-binary', 'femboy', 'other', 'couple')),
    age            INTEGER NOT NULL CHECK (age BETWEEN 18 AND 99),
    -- Free-form "here to" tags, a JSON array.
    tags           TEXT NOT NULL DEFAULT '[]',
    about          TEXT NOT NULL DEFAULT '' CHECK (length(about) <= 140),
    -- Card settings: who may knock, whether strangers see the gender, and
    -- whether the card shows the city (and the person joins its room).
    knocks_from    TEXT NOT NULL DEFAULT 'anyone' CHECK (knocks_from IN ('anyone', 'members', 'nobody', 'women', 'men')),
    hide_gender    INTEGER NOT NULL DEFAULT 0,
    hide_city      INTEGER NOT NULL DEFAULT 0,
    no_receipts    INTEGER NOT NULL DEFAULT 0,
    no_calls       INTEGER NOT NULL DEFAULT 0,
    -- The city this person picked, and the country they were in then;
    -- empty for the city guessed from their address.
    picked_city         TEXT NOT NULL DEFAULT '',
    picked_city_country TEXT NOT NULL DEFAULT '',
    -- How they describe their gender inside the gender group, up to three
    -- orientation words (comma-separated), whether the card shows them,
    -- and the pride flag the face wears (internal/user/identity.go).
    gender_word      TEXT NOT NULL DEFAULT '' CHECK (length(gender_word) <= 24),
    orientation      TEXT NOT NULL DEFAULT '',
    show_orientation INTEGER NOT NULL DEFAULT 0,
    flag             TEXT NOT NULL DEFAULT '',
    -- Typed by the user ("Mumbai"). Optional.
    location       TEXT NOT NULL DEFAULT '' CHECK (length(location) <= 40),
    -- Two-letter country code from GeoIP at sign-up. NULL when unknown.
    country_code   TEXT NULL,
    photo_media_id INTEGER NULL REFERENCES media (id) ON DELETE SET NULL,
    email          TEXT NULL COLLATE NOCASE,
    password_hash  TEXT NULL,
    -- Member names are unique. Guest names are not (NULLs never clash).
    member_key     TEXT GENERATED ALWAYS AS (CASE WHEN kind = 'member' THEN name_key END) STORED,
    -- Raised to cancel every token the user holds (ban, role change).
    token_version  INTEGER NOT NULL DEFAULT 0,
    banned_until   DATETIME NULL,
    muted_until    DATETIME NULL,
    -- When the owner deleted the account. The row is kept, switched off,
    -- so signing in can bring it back (internal/janitor/accounts.go).
    deleted_at     DATETIME NULL,
    -- HMAC of the client IP. Used only for IP bans. The raw IP is never stored.
    ip_hash        BLOB NULL,
    -- HMAC of the network the account was made on: the address on IPv4,
    -- the /64 on IPv6 (internal/auth limitNetwork). A ban watches it for a
    -- while, so new accounts from there are slowed (watched_networks).
    net_hash       BLOB NULL,
    -- The terms version the user agreed to, and when. A later change to the
    -- terms can ask again.
    terms_version     TEXT NULL,
    terms_accepted_at DATETIME NULL,
    last_seen_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_member_credentials CHECK (kind = 'guest' OR (email IS NOT NULL AND password_hash IS NOT NULL))
);
CREATE UNIQUE INDEX uniq_email ON users (email);
CREATE UNIQUE INDEX uniq_member_key ON users (member_key);
CREATE INDEX idx_guest_sweep ON users (kind, last_seen_at);
-- Claiming a guest name looks up older guests with that name.
CREATE INDEX idx_guest_name ON users (kind, name_key);
-- The janitor finds deleted accounts whose time to be erased has come.
CREATE INDEX idx_users_deleted ON users (deleted_at) WHERE deleted_at IS NOT NULL;

-- A room is made with is_live = 0 and turned on when ready.
CREATE TABLE rooms (
    id         INTEGER PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL CHECK (length(name) <= 64),
    is_live    INTEGER NOT NULL DEFAULT 0,
    created_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- What a room that opens by itself is for: "IN", "IN/Mumbai", or a tag
    -- ("#music"). NULL for the main room and admins' rooms.
    place      TEXT NULL
);
CREATE UNIQUE INDEX uniq_room_place ON rooms (place) WHERE place IS NOT NULL;

INSERT INTO rooms (id, slug, name, is_live) VALUES (1, 'main', 'Main Room', 1);

-- Images only. Files are on disk as <variant>/<file_key>.jpg.
CREATE TABLE media (
    id         INTEGER PRIMARY KEY,
    owner_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- A blurred image is its own row and points at the original. The sender
    -- and moderators can still open the original; everyone else gets only
    -- the blurred copy (docs/private-images.md).
    source_id  INTEGER NULL REFERENCES media (id) ON DELETE CASCADE,
    file_key   TEXT NOT NULL UNIQUE,
    sha256     BLOB NOT NULL,
    width      INTEGER NOT NULL,
    height     INTEGER NOT NULL,
    bytes      INTEGER NOT NULL,
    -- A voice note's length, as its recorder measured it (0 for images),
    -- so a listener sees it before playing a play-once note.
    duration_ms INTEGER NOT NULL DEFAULT 0,
    removed_at DATETIME NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_media_sha256 ON media (sha256);
CREATE INDEX idx_media_source ON media (source_id);
CREATE INDEX idx_media_owner ON media (owner_id);

-- A removed image can never be uploaded again, by anyone.
CREATE TABLE banned_media_hashes (
    sha256     BLOB NOT NULL PRIMARY KEY,
    created_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Exactly one of room_id and recipient_id is set.
CREATE TABLE messages (
    id           INTEGER PRIMARY KEY,
    room_id      INTEGER NULL REFERENCES rooms (id) ON DELETE CASCADE,
    recipient_id INTEGER NULL REFERENCES users (id) ON DELETE CASCADE,
    sender_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    sender_name  TEXT NOT NULL,
    body         TEXT NOT NULL DEFAULT '' CHECK (length(body) <= 1000),
    media_id     INTEGER NULL REFERENCES media (id) ON DELETE SET NULL,
    -- The image opens one time for each viewer.
    view_once    INTEGER NOT NULL DEFAULT 0,
    hidden_at    DATETIME NULL,

    CHECK ((room_id IS NULL) <> (recipient_id IS NULL))
);
CREATE INDEX idx_messages_room ON messages (room_id, id);
CREATE INDEX idx_messages_sender ON messages (sender_id, id);
-- Partial: room lines, most messages, have neither, so they skip two
-- index writes. Lookups by value (media_id = ?) still use them.
CREATE INDEX idx_messages_recipient ON messages (recipient_id) WHERE recipient_id IS NOT NULL;
CREATE INDEX idx_messages_media ON messages (media_id) WHERE media_id IS NOT NULL;

-- One row for each (message, viewer) that opened a view-once image. There
-- is no foreign key to messages: messages are saved in the background, and
-- someone can open the image before its row is saved.
CREATE TABLE message_views (
    message_id INTEGER NOT NULL,
    viewer_id  INTEGER NOT NULL,
    viewed_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (message_id, viewer_id)
) WITHOUT ROWID;

-- Letters are slow mail between members who have talked. They are written
-- in an open chat and arrive hours later.
CREATE TABLE letters (
    id           INTEGER PRIMARY KEY,
    sender_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recipient_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    sender_name  TEXT NOT NULL,
    body         TEXT NOT NULL CHECK (length(body) <= 1000),
    deliver_at   DATETIME NOT NULL,
    delivered_at DATETIME NULL
);
CREATE INDEX idx_letters_due ON letters (delivered_at, deliver_at);
CREATE INDEX idx_letters_pending ON letters (sender_id, recipient_id, delivered_at);
CREATE INDEX idx_letters_recipient ON letters (recipient_id);

CREATE TABLE blocks (
    blocker_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    blocked_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (blocker_id, blocked_id)
) WITHOUT ROWID;
CREATE INDEX idx_blocks_blocked ON blocks (blocked_id);

-- evidence is a copy taken when the report is made, so it stays after the
-- reported content is deleted.
CREATE TABLE reports (
    id             INTEGER PRIMARY KEY,
    reporter_id    INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    target_type    TEXT NOT NULL CHECK (target_type IN ('message', 'media', 'user')),
    target_id      INTEGER NOT NULL,
    target_user_id INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    reason         TEXT NOT NULL CHECK (reason IN ('spam', 'harassment', 'nudity', 'violence', 'hate', 'underage', 'scam', 'other')),
    note           TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 500),
    evidence       TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'actioned', 'dismissed')),
    handled_by     INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    handled_at     DATETIME NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX uniq_reporter_target ON reports (reporter_id, target_type, target_id);
CREATE INDEX idx_reports_queue ON reports (status, id);
CREATE INDEX idx_reports_target ON reports (target_type, target_id, status);
-- Only the open reports. Reports are never deleted, and the janitor asks
-- what the open ones need while it holds the write lock
-- (moderation.MediaReportsNeed), so the closed ones must not slow that down.
CREATE INDEX idx_reports_open ON reports (target_type, target_id) WHERE status = 'open';

-- A log of every moderation action. Rows are only added, never edited,
-- with one exception: erasing an account for good blanks target_name on
-- its own delete_account and restore_account rows (internal/janitor,
-- deleteUsers). A deleted user's ids here become NULL.
-- view_media: staff opened someone else's image. The room actions keep the
-- room id in target_id. delete_account and restore_account are done by the
-- account's owner, so the actor is the target.
CREATE TABLE mod_actions (
    id             INTEGER PRIMARY KEY,
    actor_id       INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    action         TEXT NOT NULL CHECK (action IN ('remove_message', 'remove_media', 'kick', 'mute', 'ban', 'unban', 'set_role',
                        'add_word', 'remove_word', 'dismiss_report', 'auto_hide', 'view_media', 'unmute',
                        'open_room', 'rename_room', 'close_room', 'set_switch', 'reset_two_step', 'delete_account', 'restore_account')),
    target_user_id INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    target_name    TEXT NOT NULL DEFAULT '',
    target_id      INTEGER NULL,
    detail         TEXT NOT NULL DEFAULT '' CHECK (length(detail) <= 500),
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_mod_actions_target_user ON mod_actions (target_user_id);

-- The live word filter. A phrase (several words) can only block.
CREATE TABLE banned_words (
    id         INTEGER PRIMARY KEY,
    word       TEXT NOT NULL UNIQUE COLLATE NOCASE,
    action     TEXT NOT NULL CHECK (action IN ('mask', 'block')),
    created_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Short on purpose: Indian mobile networks put many people behind one IP
-- (CGNAT), so an IP ban always ends.
CREATE TABLE ip_bans (
    ip_hash    BLOB NOT NULL PRIMARY KEY,
    expires_at DATETIME NOT NULL,
    reason     TEXT NOT NULL DEFAULT '',
    created_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_ip_bans_expires ON ip_bans (expires_at);

-- The keyed hash of the email of a banned account erased for good, kept
-- until its ban ends, so the same email cannot sign up again
-- (internal/janitor keepRunningBans). The email itself is gone.
CREATE TABLE banned_emails (
    email_hash BLOB NOT NULL PRIMARY KEY,
    expires_at DATETIME NOT NULL
);

-- Device signals (internal/device): keyed hashes of a browser's stored id
-- and of its coarse traits, never the raw values. A signal for moderators,
-- never a ban on its own.
CREATE TABLE devices (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind      TEXT NOT NULL CHECK (kind IN ('id', 'print', 'screen', 'locale', 'hardware', 'render')),
    hash      BLOB NOT NULL,
    last_seen DATETIME NOT NULL,
    PRIMARY KEY (user_id, kind, hash)
);
CREATE INDEX idx_devices_hash ON devices (kind, hash);
CREATE INDEX idx_devices_seen ON devices (last_seen);

-- A banned account's device hashes, kept for as long as the ban, even
-- after the account is deleted (no foreign key on purpose).
CREATE TABLE banned_devices (
    kind           TEXT NOT NULL CHECK (kind IN ('id', 'print', 'screen', 'locale', 'hardware', 'render')),
    hash           BLOB NOT NULL,
    banned_user_id INTEGER NOT NULL,
    banned_name    TEXT NOT NULL,
    -- The banned account's network: a similar device on the same network
    -- counts as the same person (internal/device Match).
    ip_hash        BLOB NULL,
    -- Set by an automatic ban on a similar device: the banned account it
    -- matched. Such a ban is short, so the desk lists it until a moderator
    -- decides (internal/device Suspects). No foreign key, like the rest.
    matched_user_id INTEGER NULL,
    expires_at     DATETIME NOT NULL,
    -- Until when a similar device on ip_hash counts as this person: at
    -- most 7 days into the ban, as networks are shared. NULL: never (an
    -- automatic ban on a similar device; internal/device networkMatchEnd).
    network_until  DATETIME NULL,
    -- Set by an automatic ban on the same browser: the account whose ban
    -- it copied (or that one's own source). A moderator's later ban or
    -- Unban of that account carries to the copy (internal/device, review
    -- note 78).
    source_user_id INTEGER NULL,
    PRIMARY KEY (kind, hash, banned_user_id)
);
CREATE INDEX idx_banned_devices_user ON banned_devices (banned_user_id);

-- Accounts a moderator unbanned: a similar device never bans them on
-- arrival again (internal/device Unban). The same browser still does.
CREATE TABLE devices_cleared (
    user_id INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE
);

-- Karma (internal/karma): what each person did, and when. Points are not
-- stored: they come from the rules when a score is read, so changing the
-- rules changes every score at once.
CREATE TABLE karma_events (
    id      INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    event   TEXT NOT NULL,
    at      DATETIME NOT NULL,
    -- Who caused it, for rules that count people not events (karma Distinct).
    actor_id INTEGER NULL
);
CREATE INDEX idx_karma_user_at ON karma_events (user_id, at);
CREATE INDEX idx_karma_at ON karma_events (at);

-- Busy hours (internal/busy): for each place room ("IN", "IN/Mumbai") and
-- UTC hour of the day, how many hourly samples were taken and how many
-- people they counted in all. Only counts, never who.
CREATE TABLE place_hours (
    place     TEXT NOT NULL,
    hour      INTEGER NOT NULL CHECK (hour BETWEEN 0 AND 23),
    samples   INTEGER NOT NULL,
    people    INTEGER NOT NULL,
    -- The last sample's hour, in hours since 1970, so a restart within
    -- the hour does not count it twice.
    last_slot INTEGER NOT NULL,
    PRIMARY KEY (place, hour)
) WITHOUT ROWID;

-- The second sign-in step for staff (internal/twostep). turned_on_at is
-- NULL until the first code proves the app holds the secret. last_step is
-- the newest 30-second window whose code was used, so no code works twice.
CREATE TABLE staff_two_step (
    user_id      INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret       TEXT NOT NULL,
    turned_on_at DATETIME NULL,
    last_step    INTEGER NOT NULL DEFAULT 0
);

-- Ways in that staff switched off during an attack (internal/switches).
-- A missing row is on.
CREATE TABLE switches (
    name       TEXT PRIMARY KEY,
    off        INTEGER NOT NULL,
    changed_by INTEGER NULL REFERENCES users (id) ON DELETE SET NULL,
    changed_at DATETIME NOT NULL
);

-- An index on every column that points at users or media, so deleting a
-- guest or a photo finds the rows pointing at it without a full scan
-- (docs/perf/database-indexes.md). Partial: only rows that point somewhere.
CREATE INDEX idx_users_photo ON users (photo_media_id) WHERE photo_media_id IS NOT NULL;
CREATE INDEX idx_users_muted ON users (muted_until) WHERE muted_until IS NOT NULL;
CREATE INDEX idx_users_banned ON users (banned_until) WHERE banned_until IS NOT NULL;
CREATE INDEX idx_reports_target_user ON reports (target_user_id) WHERE target_user_id IS NOT NULL;
CREATE INDEX idx_reports_handled_by ON reports (handled_by) WHERE handled_by IS NOT NULL;
CREATE INDEX idx_mod_actions_actor ON mod_actions (actor_id) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_rooms_created_by ON rooms (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX idx_banned_media_hashes_by ON banned_media_hashes (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX idx_banned_words_by ON banned_words (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX idx_ip_bans_by ON ip_bans (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX idx_switches_by ON switches (changed_by) WHERE changed_by IS NOT NULL;

-- Rooms a person left (joined = 0) among the ones the server gives them,
-- or joined (1) beyond them (internal/rooms/choices.go). The main room is
-- never here: it cannot be left.
CREATE TABLE room_choices (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    room_id INTEGER NOT NULL REFERENCES rooms (id) ON DELETE CASCADE,
    joined  INTEGER NOT NULL,
    PRIMARY KEY (user_id, room_id)
) WITHOUT ROWID;
CREATE INDEX idx_room_choices_room ON room_choices (room_id);

-- Networks a ban came from, watched for a while after it: a new account
-- made there gets a harder sign-up puzzle and waits before it may knock or
-- send photos (internal/moderation WatchNetwork, finding F123).
CREATE TABLE watched_networks (
    net_hash   BLOB NOT NULL PRIMARY KEY,
    expires_at DATETIME NOT NULL
);
