import type { Banquet, NewBanquet, Paise } from '@/lib/types';

/** Banquet GST rate shown on estimates (server computes the real invoice). */
export const BANQUET_GST_BP = 1800;

/** Pre-tax estimate: hall + plates × per-plate + extras. */
export function banquetSubtotal(b: Pick<NewBanquet | Banquet, 'hallPaise' | 'plates' | 'perPlatePaise' | 'extrasPaise'>): Paise {
  return b.hallPaise + b.plates * b.perPlatePaise + b.extrasPaise;
}

export function gstOn(p: Paise, bp = BANQUET_GST_BP): Paise {
  return Math.round((p * bp) / 10_000);
}
