# Pandawan HMS — API contract (MVP)

Single source of truth for every endpoint. Backend modules implement it; the
Expo app calls it through `app/src/lib/api.ts` using the types in
`app/src/lib/types.ts` (which mirror `internal/domain`). **Change this file
first, then code.**

Conventions
- JSON, camelCase. Money is integer **paise** (`*Paise`). Dates `YYYY-MM-DD`, timestamps RFC3339 UTC.
- Staff auth: `Authorization: Bearer <token>`. `?token=` is accepted only on routes a browser opens directly: `/api/live`, `/api/invoices/{id}/html`, `/api/qr/sheet`, `/api/qr/{token}.png`. Owner may call every staff route.
- Errors: `{ "error": "message" }` with 400 / 401 / 403 / 404 / 409 / 429. The message is one human-readable line (no "invalid input" / "conflict" prefix). 429 carries `Retry-After`.
- Every create endpoint a client may retry requires an `Idempotency-Key` header
  (8–100 chars). Repeating it returns the original resource (200), never a duplicate.
- Status changes are compare-and-set: send `{ "from": "...", "to": "..." }`; 409 if
  the current state is not `from` (someone else moved it — re-fetch).
- Live updates: `GET /api/live?topics=orders,requests,rooms` (SSE). Event
  `{topic, type, data}`. Event types: `order.created`, `order.status`,
  `request.created`, `request.status`, `room.status`, `reservation.created`,
  `stay.checked_in`, `stay.checked_out`.

Roles: `owner`, `frontdesk`, `kitchen`, `housekeeping`.

---

## auth (done)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /api/auth/staff | public | → `Staff[]` |
| POST | /api/auth/login | public | `{staffId, pin}` (pin is a string) → `{token, staff}`. Wrong PINs are throttled: 5 per account per caller IP and 20 per account per 15 min → 429 |
| GET | /api/auth/me | any | → `Staff` |

## frontdesk — rooms, reservations, check-in (`internal/modules/frontdesk`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /api/rooms | any staff | → `RoomBoardItem[]` (room + active stay summary + today's arrival) |
| PATCH | /api/rooms/{id} | frontdesk (status), owner (tariff) | `{status?: {from,to}, tariffPaise?}` → `Room`. Tariff change is audited (`tariff.change`). Allowed manual status moves: vacant↔maintenance, dirty→vacant |
| GET | /api/reservations?from=&to= | frontdesk | → `Reservation[]` overlapping the range (excludes cancelled unless `&all=1`) |
| POST | /api/reservations | frontdesk | Idempotency-Key. `NewReservation` → `Reservation`. Rejects 409 if `roomId` given and the room is booked for an overlapping range. Check-in can't be in the past (400); room-type stock is shared with the booking widget, so a full type gets 409 |
| PATCH | /api/reservations/{id} | frontdesk | `{status?: {from,to}, roomId?}` → `Reservation`. pending→booked (confirm, audited `reservation.confirm`), booked/pending→cancelled (audited `reservation.cancel`) |
| POST | /api/stays | frontdesk | **Check-in.** Idempotency-Key. `{roomId, guestId, reservationId?, adults}` → `Stay`. Room must be `vacant` (CAS → `occupied`); reservation → `checked_in`. Tariff locked from room. Publishes `stay.checked_in`, `room.status` |
| GET | /api/stays?status=active | frontdesk | → `Stay[]` |
| GET | /api/stays/{id} | frontdesk | → `Stay` |

## guests — CRM & KYC (`internal/modules/guests`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /api/guests?q= | frontdesk | → `Guest[]` (name/phone contains q, latest 50) |
| POST | /api/guests | frontdesk | Idempotency-Key. `NewGuest` → `Guest`. If a guest with the same phone exists, returns it (200) and updates blank fields |
| GET | /api/guests/{id} | frontdesk | → `GuestDetail` (guest + stays history) |
| PATCH | /api/guests/{id} | frontdesk | partial `NewGuest` → `Guest` |
| POST | /api/guests/{id}/kyc | frontdesk | multipart, field `image` (jpeg/png ≤ 5 MB) → `Guest` (hasIdImage=true). Overwrites (idempotent) |
| GET | /api/guests/{id}/kyc | frontdesk | → image bytes |
| POST | /api/kyc/ocr | frontdesk | multipart `image` → `OcrResult` (best-effort fields; MVP provider may return empty fields — app falls back to manual entry) |

## portal — guest QR (public, no app) (`internal/modules/portal`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /q/{token} | public | mobile web page (HTML embedded from `internal/modules/portal/portal.html`). Unknown token: same page with status 404 |
| GET | /api/portal/{token} | public | → `PortalInfo` |
| POST | /api/portal/{token}/orders | public | Idempotency-Key. `{items: [{menuItemId, qty}], note}` → `Order`. Prices snapshotted server-side. Room orders attach the active stay. Publishes `order.created` |
| GET | /api/portal/{token}/orders | public | → `Order[]` for this room's active stay / this table today |
| POST | /api/portal/{token}/requests | public | Idempotency-Key. `{type, note}` → `ServiceRequest`. Types come from `PortalInfo.requestTypes`: garden tables have no towels/laundry; a room with no guest checked in gets 409. Publishes `request.created` |
| PUT | /api/portal/{token}/dnd | public (room with a guest checked in, else 409) | `{dnd: bool}` → `{dnd}`. Publishes `room.status`. Checkout clears DND |

## kitchen — KOT & menu (`internal/modules/kitchen`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /api/orders?scope=active\|today | kitchen, frontdesk | → `Order[]` (active = new/preparing/ready) |
| PATCH | /api/orders/{id} | kitchen | `{from, to}` → `Order`. On `delivered` for a room order with a stay: post folio line `order:{id}` (kind food) in the same tx. Publishes `order.status` |
| GET | /api/menu | any staff | → `MenuItem[]` (all, incl. unavailable) |
| POST | /api/menu | owner | Idempotency-Key. `NewMenuItem` → `MenuItem` |
| PATCH | /api/menu/{id} | kitchen (available), owner (all) | partial → `MenuItem` |

## housekeeping — service requests (`internal/modules/housekeeping`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /api/requests?scope=open\|today | housekeeping, frontdesk | → `ServiceRequest[]` |
| POST | /api/requests | any staff | Idempotency-Key. `{roomId?, tableId?, type, note}` → `ServiceRequest` |
| PATCH | /api/requests/{id} | housekeeping | `{from, to, assignedTo?}` → `ServiceRequest`. When a `checkout_clean` goes `done`, room dirty→vacant (CAS). Publishes `request.status` (+ `room.status`) |

## billing — folio, checkout, invoices, banquets (`internal/modules/billing`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /api/stays/{id}/folio | frontdesk | → `{lines, pendingLines, totals}`. For an active stay `pendingLines` are the room nights checkout will post as of today; `totals` include them, so they match the invoice if the guest checked out now |
| POST | /api/stays/{id}/charges | frontdesk | Idempotency-Key. `{kind: 'service', description, amountPaise}` → `FolioLine`. Audited `folio.charge` |
| POST | /api/stays/{id}/discount | frontdesk | Idempotency-Key. `{amountPaise (>0), reason}` → `FolioLine` (negative). Audited `discount.add` |
| DELETE | /api/folio-lines/{id} | owner | Audited `folio.delete`. 409 if the stay is closed. The line's ref is remembered, so a late retry of the original charge/discount request gets 409 instead of posting it again |
| POST | /api/stays/{id}/checkout | frontdesk | `{billToName?, billToGstin?, paymentMode}` → `Invoice`. Posts each night as `room:{stayId}:{date}`, freezes invoice (UNIQUE stay_id ⇒ repeat returns the same invoice), closes stay, room → dirty, reservation → checked_out, clears DND, raises `checkout_clean` request (key `checkout:{stayId}`), audited `invoice.issue`. Publishes `stay.checked_out`, `room.status`, `request.created` |
| GET | /api/invoices?from=&to= | frontdesk | → `InvoiceSummary[]` |
| GET | /api/invoices/{id} | frontdesk | → `Invoice` |
| GET | /api/invoices/{id}/html | frontdesk (token via `?token=`) | printable GST tax invoice HTML (app prints with expo-print) |
| GET | /api/banquets | frontdesk | → `Banquet[]` |
| POST | /api/banquets | frontdesk | Idempotency-Key. `NewBanquet` → `Banquet`. Audited `banquet.create` |
| POST | /api/banquets/{id}/invoice | frontdesk | `{paymentMode}` → `Invoice` (UNIQUE banquet_id ⇒ idempotent). Audited `invoice.issue` |

Invoice numbers: `PR/<FY>/<seq>` e.g. `PR/2026-27/0001`, gapless per financial year (Apr–Mar).

## booking, QR & reports (`internal/modules/booking`)
| Method | Path | Role | Body → Response |
|---|---|---|---|
| GET | /book | public | booking widget page (embedded from `internal/modules/booking/booking.html`); embeddable via `<iframe src=".../book">` |
| GET | /api/public/availability?checkIn=&checkOut= | public | → `Availability[]` per room type |
| POST | /api/public/bookings | public | Idempotency-Key. `PublicBooking` → `{reservationId, status: 'pending'}`. 5 per client IP per minute (429). Audited `reservation.web` (staff: System). Publishes `reservation.created` |
| GET | /api/qr | owner | → `QrCode[]` (every room + garden table with its portal URL) |
| GET | /api/qr/{token}.png | owner (`?token=` ok) | QR PNG |
| GET | /api/qr/sheet | owner (`?token=`) | printable HTML sheet of all QR codes for standees |
| GET | /api/reports/today | owner | → `TodayReport` |

## audit (done)
| GET | /api/audit | owner | → `AuditEntry[]` (latest 200) |
