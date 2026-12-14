import { label, type IconName } from '@/components/ui';
import { REQUEST_TYPES, type RequestType, type ServiceRequest } from '@/lib/types';

export const REQUEST_ICON: Record<RequestType, IconName> = {
  towels: 'layers-outline',
  water: 'water-outline',
  housekeeping: 'sparkles-outline',
  checkout_clean: 'sparkles-outline',
  maintenance: 'construct-outline',
  laundry: 'shirt-outline',
  other: 'chatbubble-ellipses-outline',
};

/** Human title for a request type. */
export function requestTitle(t: RequestType): string {
  return t === 'checkout_clean' ? 'Clean after checkout' : label(t);
}

/** Types staff can raise by hand (checkout_clean is raised by checkout itself). */
export const RAISABLE_TYPES = REQUEST_TYPES.filter(
  (t): t is Exclude<RequestType, 'checkout_clean'> => t !== 'checkout_clean',
);

/** Open work first; within that, checkout cleans first; then oldest first. */
export function sortRequests(list: ServiceRequest[]): ServiceRequest[] {
  const rank = (r: ServiceRequest) => (r.status === 'done' ? 2 : 0) + (r.type === 'checkout_clean' ? 0 : 1);
  return [...list].sort((a, b) => rank(a) - rank(b) || a.createdAt.localeCompare(b.createdAt));
}
