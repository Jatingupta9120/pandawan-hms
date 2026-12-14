// All hotel dates/times are shown in IST (Asia/Kolkata, UTC+5:30, no DST),
// whatever time zone the device is set to. Mirrors internal/hoteltime on the server.
const IST_OFFSET_MS = 330 * 60_000;

/** A Date shifted so its UTC fields read as IST wall-clock time. */
function toIST(d: Date): Date {
  return new Date(d.getTime() + IST_OFFSET_MS);
}

/** IST calendar date as YYYY-MM-DD (today by default). */
export function isoDate(d: Date = new Date()): string {
  const t = toIST(d);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${t.getUTCFullYear()}-${p(t.getUTCMonth() + 1)}-${p(t.getUTCDate())}`;
}

export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Nights between two YYYY-MM-DD dates. */
export function nights(checkIn: string, checkOut: string): number {
  return Math.round((Date.parse(`${checkOut}T00:00:00Z`) - Date.parse(`${checkIn}T00:00:00Z`)) / 86_400_000);
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** RFC3339 -> "14 Dec, 3:05 pm" in IST (no Intl time-zone support needed). */
export function formatTime(ts: string): string {
  const t = toIST(new Date(ts));
  const h = t.getUTCHours();
  const m = String(t.getUTCMinutes()).padStart(2, '0');
  return `${t.getUTCDate()} ${MONTHS[t.getUTCMonth()]}, ${h % 12 || 12}:${m} ${h < 12 ? 'am' : 'pm'}`;
}

/** Minutes since an RFC3339 timestamp (for KOT ageing). */
export function minutesSince(ts: string): number {
  return Math.max(0, Math.floor((Date.now() - Date.parse(ts)) / 60_000));
}

/** "2026-12-14","2026-12-16" -> "14 – 16 Dec"; across months "30 Dec – 2 Jan". */
export function formatDateRange(from: string, to: string): string {
  const f = new Date(`${from}T00:00:00`);
  const t = new Date(`${to}T00:00:00`);
  const mon = (d: Date) => d.toLocaleString('en-IN', { month: 'short' });
  return f.getMonth() === t.getMonth() && f.getFullYear() === t.getFullYear()
    ? `${f.getDate()} – ${t.getDate()} ${mon(t)}`
    : `${f.getDate()} ${mon(f)} – ${t.getDate()} ${mon(t)}`;
}
