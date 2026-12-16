// Readable one-liners for audit entries.
import { label } from '@/components/ui';
import { formatINR } from '@/lib/money';

/** Action prefixes the owner can filter on (matches `discount.add`, `folio.delete`, ...). */
export const AUDIT_FILTERS = ['all', 'invoice', 'discount', 'folio', 'tariff', 'menu', 'reservation', 'banquet'] as const;
export type AuditFilter = (typeof AUDIT_FILTERS)[number];

export function matchesFilter(action: string, f: AuditFilter): boolean {
  return f === 'all' || action === f || action.startsWith(`${f}.`);
}

/** "discount.add" -> "Discount add". */
export function actionLabel(action: string): string {
  return label(action.replace(/\./g, ' '));
}

function formatValue(key: string, v: unknown): string {
  if (typeof v === 'number' && /paise$/i.test(key)) return formatINR(v);
  if (v && typeof v === 'object') {
    const o = v as Record<string, unknown>;
    if ('from' in o && 'to' in o) return `${formatValue(key, o.from)} → ${formatValue(key, o.to)}`;
    // A folio line: show "Laundry (4 pcs) ₹240.00" instead of raw JSON.
    if (typeof o.description === 'string' && typeof o.amountPaise === 'number')
      return `"${o.description}" ${formatINR(o.amountPaise)}`;
    if (typeof o.name === 'string') return o.name;
    return Object.entries(o)
      .filter(([, x]) => typeof x !== 'object')
      .map(([k, x]) => `${k}: ${formatValue(k, x)}`)
      .join(', ');
  }
  return String(v);
}

/** {amountPaise: 50000, reason: "late"} -> "Amount ₹500.00 · Reason late". */
export function summarizeDetail(detail: unknown, max = 160): string {
  if (detail == null || detail === '') return '';
  if (typeof detail !== 'object') return String(detail).slice(0, max);
  const parts = Object.entries(detail as Record<string, unknown>)
    .filter(([, v]) => v !== null && v !== undefined && v !== '')
    .map(([k, v]) => `${label(k.replace(/Paise$/, '').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase())} ${formatValue(k, v)}`);
  const text = parts.join(' · ');
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}
