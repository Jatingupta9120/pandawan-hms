import type { Paise } from './types';

const inr = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR', maximumFractionDigits: 2 });

/** 12345 paise -> "₹123.45". Never do money math in floats; keep paise. */
export function formatINR(p: Paise): string {
  return inr.format(p / 100);
}

/** "123.45" -> 12345. Returns NaN for invalid input. */
export function rupeesToPaise(rupees: string): Paise {
  const t = rupees.trim();
  if (!/^\d+(\.\d{1,2})?$/.test(t)) return NaN;
  const [whole, frac = ''] = t.split('.');
  return Number(whole) * 100 + Number(frac.padEnd(2, '0'));
}

/** GST basis points -> "5%". */
export function formatRate(bp: number): string {
  return `${bp / 100}%`;
}
