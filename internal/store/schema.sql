-- Single source of truth for the database schema.
-- Money is always stored as INTEGER paise. Timestamps are RFC3339 UTC text.
-- GST rates are stored in basis points (500 = 5.00%).

PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS staff (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL,
    role        TEXT NOT NULL CHECK (role IN ('owner','frontdesk','kitchen','housekeeping')),
    pin_hash    TEXT NOT NULL,
    active      INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS sessions (
    token       TEXT PRIMARY KEY,
    staff_id    INTEGER NOT NULL REFERENCES staff(id),
    expires_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rooms (
    id            INTEGER PRIMARY KEY,
    number        TEXT NOT NULL UNIQUE,
    type          TEXT NOT NULL,
    tariff_paise  INTEGER NOT NULL,
    status        TEXT NOT NULL DEFAULT 'vacant' CHECK (status IN ('vacant','occupied','dirty','maintenance')),
    dnd           INTEGER NOT NULL DEFAULT 0,
    qr_token      TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS garden_tables (
    id        INTEGER PRIMARY KEY,
    label     TEXT NOT NULL UNIQUE,
    qr_token  TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS guests (
    id          INTEGER PRIMARY KEY,
    idempotency_key TEXT UNIQUE,
    name        TEXT NOT NULL,
    phone       TEXT NOT NULL,
    email       TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    id_type     TEXT NOT NULL DEFAULT '',     -- aadhaar | passport | dl | voter
    id_number   TEXT NOT NULL DEFAULT '',
    id_image    TEXT NOT NULL DEFAULT '',     -- relative path under DATA_DIR/kyc
    gstin       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_guests_phone ON guests(phone);

CREATE TABLE IF NOT EXISTS reservations (
    id               INTEGER PRIMARY KEY,
    idempotency_key  TEXT UNIQUE,
    guest_id         INTEGER NOT NULL REFERENCES guests(id),
    room_id          INTEGER REFERENCES rooms(id),
    room_type        TEXT NOT NULL,
    check_in_date    TEXT NOT NULL,   -- YYYY-MM-DD
    check_out_date   TEXT NOT NULL,   -- YYYY-MM-DD (exclusive)
    adults           INTEGER NOT NULL DEFAULT 1,
    source           TEXT NOT NULL DEFAULT 'walkin' CHECK (source IN ('walkin','phone','direct_web','ota')),
    status           TEXT NOT NULL DEFAULT 'booked' CHECK (status IN ('pending','booked','checked_in','checked_out','cancelled')),
    note             TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_res_dates ON reservations(check_in_date, check_out_date);

CREATE TABLE IF NOT EXISTS stays (
    id               INTEGER PRIMARY KEY,
    idempotency_key  TEXT UNIQUE,
    room_id          INTEGER NOT NULL REFERENCES rooms(id),
    guest_id         INTEGER NOT NULL REFERENCES guests(id),
    reservation_id   INTEGER REFERENCES reservations(id),
    tariff_paise     INTEGER NOT NULL,      -- tariff locked at check-in
    adults           INTEGER NOT NULL DEFAULT 1,
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','closed')),
    checked_in_at    TEXT NOT NULL,
    checked_out_at   TEXT
);
-- A room can have at most one active stay: makes double check-in impossible.
CREATE UNIQUE INDEX IF NOT EXISTS uq_active_stay_per_room ON stays(room_id) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS menu_items (
    id           INTEGER PRIMARY KEY,
    name         TEXT NOT NULL,
    category     TEXT NOT NULL,
    price_paise  INTEGER NOT NULL,
    veg          INTEGER NOT NULL DEFAULT 1,
    available    INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS orders (
    id               INTEGER PRIMARY KEY,
    idempotency_key  TEXT NOT NULL UNIQUE,
    source           TEXT NOT NULL CHECK (source IN ('room','garden','staff')),
    room_id          INTEGER REFERENCES rooms(id),
    table_id         INTEGER REFERENCES garden_tables(id),
    stay_id          INTEGER REFERENCES stays(id),
    status           TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new','preparing','ready','delivered','cancelled')),
    note             TEXT NOT NULL DEFAULT '',
    total_paise      INTEGER NOT NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);

CREATE TABLE IF NOT EXISTS order_items (
    id            INTEGER PRIMARY KEY,
    order_id      INTEGER NOT NULL REFERENCES orders(id),
    menu_item_id  INTEGER NOT NULL REFERENCES menu_items(id),
    name          TEXT NOT NULL,       -- snapshot at order time
    price_paise   INTEGER NOT NULL,    -- snapshot at order time
    qty           INTEGER NOT NULL CHECK (qty > 0)
);

CREATE TABLE IF NOT EXISTS service_requests (
    id               INTEGER PRIMARY KEY,
    idempotency_key  TEXT NOT NULL UNIQUE,
    room_id          INTEGER REFERENCES rooms(id),
    table_id         INTEGER REFERENCES garden_tables(id),
    type             TEXT NOT NULL CHECK (type IN ('housekeeping','maintenance','towels','water','laundry','checkout_clean','other')),
    note             TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','in_progress','done')),
    assigned_to      INTEGER REFERENCES staff(id),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

-- Every chargeable thing on a stay. `ref` is a natural key so each charge is
-- posted at most once (e.g. 'order:12', 'room:5', 'discount:<idempotency-key>').
CREATE TABLE IF NOT EXISTS folio_lines (
    id            INTEGER PRIMARY KEY AUTOINCREMENT, -- ids are never reused: audit entries point at them
    stay_id       INTEGER NOT NULL REFERENCES stays(id),
    ref           TEXT NOT NULL UNIQUE,
    kind          TEXT NOT NULL CHECK (kind IN ('room','food','service','banquet','discount')),
    description   TEXT NOT NULL,
    amount_paise  INTEGER NOT NULL,   -- pre-tax; negative for discounts
    gst_rate_bp   INTEGER NOT NULL,
    hsn_sac       TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
);

-- Refs of folio lines the owner deleted. A ref is also the line's idempotency
-- marker, so this keeps a late retry of the original request from posting it again.
CREATE TABLE IF NOT EXISTS folio_line_voids (
    ref         TEXT PRIMARY KEY,
    stay_id     INTEGER NOT NULL REFERENCES stays(id),
    deleted_at  TEXT NOT NULL
);

-- One invoice per stay (UNIQUE stay_id) or per banquet (UNIQUE banquet_id): checkout is idempotent.
CREATE TABLE IF NOT EXISTS invoices (
    id              INTEGER PRIMARY KEY,
    number          TEXT NOT NULL UNIQUE,
    stay_id         INTEGER UNIQUE REFERENCES stays(id),
    banquet_id      INTEGER UNIQUE REFERENCES banquets(id),
    bill_to_name    TEXT NOT NULL,
    bill_to_gstin   TEXT NOT NULL DEFAULT '',
    subtotal_paise  INTEGER NOT NULL,
    cgst_paise      INTEGER NOT NULL,
    sgst_paise      INTEGER NOT NULL,
    total_paise     INTEGER NOT NULL,
    payment_mode    TEXT NOT NULL DEFAULT 'cash' CHECK (payment_mode IN ('cash','upi','card','bank','credit')),
    lines_json      TEXT NOT NULL,    -- frozen copy of the lines + tax breakup
    created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS banquets (
    id               INTEGER PRIMARY KEY,
    idempotency_key  TEXT NOT NULL UNIQUE,
    customer_name    TEXT NOT NULL,
    customer_phone   TEXT NOT NULL,
    customer_gstin   TEXT NOT NULL DEFAULT '',
    event_date       TEXT NOT NULL,
    hall_paise       INTEGER NOT NULL DEFAULT 0,
    plates           INTEGER NOT NULL DEFAULT 0,
    per_plate_paise  INTEGER NOT NULL DEFAULT 0,
    extras_paise     INTEGER NOT NULL DEFAULT 0,
    status           TEXT NOT NULL DEFAULT 'booked' CHECK (status IN ('booked','billed','cancelled')),
    created_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_log (
    id          INTEGER PRIMARY KEY,
    staff_id    INTEGER REFERENCES staff(id),
    action      TEXT NOT NULL,     -- e.g. 'discount.add', 'folio.edit', 'tariff.change'
    entity      TEXT NOT NULL,
    entity_id   INTEGER NOT NULL,
    detail      TEXT NOT NULL,     -- JSON
    created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_log(created_at);
