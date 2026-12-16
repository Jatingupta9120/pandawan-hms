# Pandawan HMS — hotel management system + QR concierge

A complete, open-source **hotel property management system (PMS)** for an Indian
resort: front desk, room calendar, guest KYC, **QR food ordering from rooms and
garden tables**, live kitchen tickets (KOT), housekeeping, **GST invoicing**,
banquets, a zero-commission direct booking widget and an owner dashboard.

Built by **Kiwileaf** for The Pandawan Resort, Hastinapur.

- **Backend:** Go 1.26, standard-library HTTP, SQLite (pure Go, no CGO): `cmd/`, `internal/`
- **Staff app:** Expo SDK 58 / React Native / TypeScript for Android, iOS and web: `app/`
- **Guest pages:** the QR ordering portal and the booking widget are lightweight
  web pages served by the Go server, so guests don't install anything.

| Room board | Bookings | Guest folio (GST) | Kitchen (KOT) |
|---|---|---|---|
| <img src="docs/screenshots/02-rooms.png" width="200"> | <img src="docs/screenshots/05-bookings.png" width="200"> | <img src="docs/screenshots/04-folio.png" width="200"> | <img src="docs/screenshots/08-kot.png" width="200"> |

| Housekeeping tasks | Owner overview | Guest QR portal | Direct booking widget |
|---|---|---|---|
| <img src="docs/screenshots/07-tasks.png" width="200"> | <img src="docs/screenshots/10-owner.png" width="200"> | <img src="docs/screenshots/11-guest-qr-portal.png" width="200"> | <img src="docs/screenshots/12-booking-widget.png" width="200"> |

### Highlights

- **Money-safe by design:** integer paise everywhere, idempotency keys on every create, claim-once folio lines, compare-and-set status changes. A double tap or network retry never double-charges.
- **Indian GST built in:** CGST/SGST split per slab, HSN/SAC codes, gapless financial-year invoice numbers (`PR/2026-27/0001`), and the amount in words in lakh/crore.
- **Real-time:** a guest orders from the room QR and the kitchen tablet beeps; delivery posts the charge to the guest's bill automatically.
- **Privacy:** Aadhaar numbers are stored masked (`XXXX XXXX 1234`) and ID photos are served to front desk staff only.
- **Modular:** each feature is a Go module registered with one line, with an API contract in `docs/API.md`.

## Features → where they live

| # | Deliverable | Backend module | App screens |
|---|---|---|---|
| 1 | Front desk & room calendar, check-in/out, reservations, Guest CRM & KYC | `frontdesk`, `guests` | Rooms, Bookings (calendar), Guests, Check-in |
| 2 | Room & garden QR ordering portal (food, housekeeping, DND, maintenance) | `portal` (`/q/{token}`) | — (guest web page) |
| 3 | Kitchen KOT with alerts, automatic folio billing, housekeeping routing | `kitchen`, `folio`, `housekeeping` | Kitchen, Menu, Tasks |
| 4 | GST invoices, direct booking widget, banquet billing, owner audit log | `billing`, `booking` (`/book`), `audit` | Folio, Invoice, Billing, Owner |
| 5 | QR code generation | `booking` (`/api/qr/sheet`) | Owner → QR codes |

The API contract is in `docs/API.md`. The rules each module follows are in `docs/AGENT_BRIEF.md`.

## Run locally

```bash
# backend (creates ./data/pandawan.db and seeds demo data on first run)
go run ./cmd/server                 # http://localhost:8080

# staff app
cd app
npm install                         # first time only
npx expo start                      # press w for web, a for Android, or scan with Expo Go
```

For a phone on the same Wi-Fi, start the app with the backend's LAN address:
`EXPO_PUBLIC_API_URL=http://192.168.x.x:8080 npx expo start`. You can also change
it on the login screen under "Server".

### Demo logins (seeded; change before go-live)

| Staff | PIN |
|---|---|
| Owner | 1111 |
| Front Desk | 2222 |
| Kitchen | 3333 |
| Housekeeping | 4444 |

Demo data: rooms 101–108 (Deluxe ₹3,500), 201–206 (Super Deluxe ₹5,000), 301–303
(Cottage Suite ₹8,500), garden tables T1–T8, and a 17-item menu.

- Guest portal: log in as Owner → Owner → QR codes. Open any room or table link.
- Booking widget: <http://localhost:8080/book>

## Configuration (env)

| Var | Default | Notes |
|---|---|---|
| `ADDR` | `:8080` | listen address |
| `DATA_DIR` | `./data` | SQLite DB and KYC images. Back up this folder daily |
| `PUBLIC_BASE_URL` | `http://localhost:8080` | used inside QR codes: set to the live HTTPS domain **before printing QR codes** |
| `HOTEL_NAME`, `HOTEL_GSTIN`, `HOTEL_ADDRESS`, `GST_STATE_CODE` | demo values | printed on invoices |
| `SEED_DEMO` | `true` | set `false` in production |
| `CLIENT_IP_HEADER` | empty | header the hosting proxy sets with the real client IP, used for rate limits. `CF-Connecting-IP` on Render (set in `render.yaml`). Leave empty when clients connect directly |

## Free demo hosting (Render)

`render.yaml` deploys the API, guest QR portal and booking widget on Render's free plan:
render.com → New → Blueprint → pick this repo. The QR codes use Render's URL automatically
(`RENDER_EXTERNAL_URL`). Free plan limits: the service sleeps after 15 min idle (about 1 min
to wake, so open it before a demo) and the data resets to the seeded demo data on restart.
Build the Android APK against it with `EXPO_PUBLIC_API_URL=https://<service>.onrender.com`.

## Design notes

- Money is stored as integer paise and GST rates as basis points. All GST math
  is in `internal/billing`. The rates follow GST 2.0: rooms ≤ ₹7,500 at 5%,
  above that 18%, food 5%, banquet 18%. **Confirm them with the resort's CA before go-live.**
- **Idempotency.** Create endpoints require `Idempotency-Key`. Folio lines have a
  unique natural `ref` (`order:12`, `room:5:2026-12-14`), so a charge cannot post
  twice. Checkout and banquet invoices are unique per stay or banquet. Status
  changes use compare-and-set and return 409 on a race.
- Live updates use Server-Sent Events (`/api/live`): the KOT screen, tasks and room board.
- Each feature is a module (`internal/modules/*`) registered with one line in
  `cmd/server/main.go`.

## Open questions for the resort's CA

- **Food GST:** food is billed at 5%. The Cottage Suite tariff (₹8,500) is above ₹7,500, which may make the
  resort "specified premises", where restaurant service is 18%. Change the rate in `internal/billing/gst.go` only.
- **Discounts:** discounts reduce room charges only, in the room's GST slab, and are capped at the room total.

## Before go-live (not in the MVP)

- Set the resort's real `HOTEL_GSTIN`: the default `09AAAAA0000A1Z5` is a placeholder and is printed on invoices.
- Wrong-PIN logins are throttled. 4-digit PINs still can't resist an offline attack on a stolen database, so keep `DATA_DIR` private and consider 6-digit PINs.
- Plug in a real OCR provider for ID scans. The interface is in the `guests` module; the MVP falls back to manual entry.
- HTTPS (Caddy or nginx in front), daily DB backups, `SEED_DEMO=false`.
- Foreign guests: phone validation accepts Indian mobiles only (`guests.NormalizePhone`).
- Invoices cannot be voided yet (no credit notes).
- Optional add-ons from the quote: OTA channel manager and WhatsApp notifications.
