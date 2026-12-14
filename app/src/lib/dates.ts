/** Local date as YYYY-MM-DD. */
export function isoDate(d: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00`);
  d.setDate(d.getDate() + days);
  return isoDate(d);
}

/** Nights between two YYYY-MM-DD dates. */
export function nights(checkIn: string, checkOut: string): number {
  return Math.round((Date.parse(`${checkOut}T00:00:00Z`) - Date.parse(`${checkIn}T00:00:00Z`)) / 86_400_000);
}

/** RFC3339 -> "14 Dec, 3:05 pm" in device local time. */
export function formatTime(ts: string): string {
  return new Date(ts).toLocaleString('en-IN', { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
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
