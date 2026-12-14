# Brief for module builders (read fully before writing code)

Project: Pandawan Resort HMS MVP — Go backend (`/home/jatin/pandawan-hms`) + Expo
TypeScript staff app (`/home/jatin/pandawan-hms/app`). Scope source: the Kiwileaf
quotation (front desk & room calendar, guest CRM/KYC, room & garden QR ordering
portal, kitchen KOT + folio sync, housekeeping routing, GST billing, direct
booking widget, banquet billing, owner audit log, QR code generation).

**Contract:** `docs/API.md` (endpoints) and `app/src/lib/types.ts` (JSON shapes).
Implement them exactly. If you must deviate, keep it minimal and list it in
your final report.

Ten builders work **in parallel in the same folder**. Edit only the files you
own (listed in your task). Never edit, reformat or "fix" another builder's
files or the shared foundation; if you need a change there, say so in your
final report. Other packages may be half-written while you work: judge only
your own package's build/test/type errors.

## Engineering rules (from the owner's CLAUDE.md — mandatory)
- **Idempotency.** Every create a client may retry takes the `Idempotency-Key`
  header (`httpapi.IdempotencyKey`), stores it in the table's UNIQUE
  `idempotency_key` column (`INSERT ... ON CONFLICT(idempotency_key) DO NOTHING`,
  then load the existing row) and returns the original resource on a repeat
  (201 when created, 200 on repeat). Natural keys where they exist (folio
  `ref`, invoice `stay_id`/`banquet_id`). Status changes are compare-and-set
  (`{from,to}` + `store.CompareAndSet`, 409 on mismatch). Money: claim-once,
  never blind increments.
- **SOLID.** Inside your module package separate SQL (repo), rules (service)
  and HTTP (handlers) — separate files is good. Use the registries already
  there (`domain.OrderTransitions`, `domain.RequestTransitions`, the tab
  registry in the app) instead of growing switches. Depend on injected
  `modules.Deps` (store, events publisher, config).
- **DRY.** Reuse the shared helpers; do not re-implement them:
  - `internal/httpapi`: `WriteJSON`, `WriteError` (wrap `domain.ErrX` to pick status), `DecodeJSON`, `PathID`, `IdempotencyKey`, `StaffFrom`, `Router.Public/Staff`.
  - `internal/store`: `InTx`, `Now`, `NotFound`, `IsUniqueViolation`, `CompareAndSet`, `Querier`.
  - `internal/domain`: statuses, transitions, `CanTransition`, errors, shared types.
  - `internal/billing`: `RateFor`, `Compute` (all GST math).
  - `internal/modules/folio`: `Post` (claim-once folio line), `List`.
  - `internal/modules/audit`: `Record` (call inside the same tx as the change).
  - `internal/roomstate`: `SetStatus` (CAS room status), `Publish`.
  - `internal/servicereq`: `Create` (idempotent service request), `Publish`.
  - `internal/orders`: `List`, `Get` (orders with items).
  - `internal/modules/guests`: `NormalizePhone`, `FindOrCreateByPhone`.
  - `internal/events`: topics; publish **after** the transaction commits.
  - App: `lib/api.ts` (`api`, `newKey`, `qs`, `ApiError`), `lib/use-fetch.ts` (`useFetch`, `useAction`), `lib/live.ts` (`useLive`), `lib/money.ts`, `lib/dates.ts`, `lib/auth.tsx` (`useAuth().can(...)`), `components/ui.tsx` (Screen, Card, Button, Field, Chips, Badge, KV, colours, `label()`).
- Money is integer paise everywhere. Timestamps RFC3339 UTC (`store.Now()`).
  "Today" for hotel logic = Asia/Kolkata local date.
- Security: parameterised SQL only; public endpoints must never expose other
  guests' data; validate all input; limit body sizes.

## Backend builders
- Your package: `internal/modules/<name>/` (a stub `<name>.go` exists — replace
  it; split into several files as you like). Keep `NewModule(d modules.Deps) *Module`
  and `Register(r *httpapi.Router)` — `cmd/server/main.go` already registers it.
- Response structs specific to your module live in your package with JSON tags
  matching `app/src/lib/types.ts`. Don't edit `internal/domain`.
- Don't touch `go.mod`/`go.sum` (only the booking builder adds the QR library).
- Tests: `<name>_test.go` using `store.Open(t.TempDir())` + `seed.Run`, and
  `httptest` through a real `httpapi.Router` (see how main.go builds it; use a
  fake/real `auth.Service` and log in seeded staff: Owner 1111, Front Desk 2222,
  Kitchen 3333, Housekeeping 4444). Cover the happy path, idempotent repeat,
  and a 409 CAS conflict.
- Verify with: `cd /home/jatin/pandawan-hms && gofmt -l internal/modules/<name> && go vet ./internal/modules/<name>/ && go test ./internal/modules/<name>/`.
  If you start the server, use `ADDR=:0`-style random high ports and a temp
  `DATA_DIR`, and stop it when done. Never use port 8080.

## App builders
- Expo SDK 58, expo-router 58, React 19.3, RN 0.88. Your training data is out
  of date: check APIs in `app/node_modules/<pkg>/build/*.d.ts` (or the
  versioned docs) before using them. Routing: `src/app/` files are screens;
  root `Stack` and role-based `Tabs` (`expo-router/js-tabs`) already exist.
- Edit only your listed screens; put extra components in
  `src/components/<your-area>/`. Don't edit `src/lib/*`, `components/ui.tsx`
  or the layouts (report needed changes instead).
- Use only already-installed packages (expo-image-picker, expo-print,
  expo-sharing, expo-audio, expo-haptics, expo-web-browser, expo-image,
  expo-linking...). **Do not run npm/npx expo install.**
- Staff use this on Android phones/tablets at the desk and in the kitchen:
  big touch targets, readable at a glance, works on narrow phones and wide
  tablets (use flexWrap grids), pull-to-refresh, clear error messages, and
  disable buttons while busy. Create the idempotency key once per user action
  (`useRef(newKey())`, reset after success) so a retry after a network error
  reuses it.
- Verify with `cd /home/jatin/pandawan-hms/app && npx tsc --noEmit` (fix every
  error in your files) and `npx expo lint` on your files if it works offline.

## Final report (keep it short)
Files written, endpoints/screens done, tests run and results, deviations from
the contract, changes you need in shared code, and known gaps.
