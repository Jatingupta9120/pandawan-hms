import type { Banquet, FolioKind } from '@/lib/types';

export const FOLIO_KIND_COLORS: Record<FolioKind, string> = {
  room: '#2E90FA',
  food: '#F79009',
  service: '#7A5AF8',
  banquet: '#0E9384',
  discount: '#D92D20',
};

export const BANQUET_COLORS: Record<Banquet['status'], string> = {
  booked: '#2E90FA',
  billed: '#12B76A',
  cancelled: '#98A2B3',
};
