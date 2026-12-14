import { label } from '@/components/ui';
import type { PaymentMode } from '@/lib/types';

/** "upi" -> "UPI", "cash" -> "Cash". */
export function formatMode(m: PaymentMode): string {
  return m === 'upi' ? 'UPI' : label(m);
}

/** Indian GSTIN: 2-digit state code + 13 alphanumerics. */
export const GSTIN_RE = /^[0-9]{2}[A-Z0-9]{13}$/;
