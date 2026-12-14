import type { Role } from './types';

/** First screen each role lands on after login. */
export const HOME_FOR: Record<Role, '/owner' | '/rooms' | '/kot' | '/tasks'> = {
  owner: '/owner',
  frontdesk: '/rooms',
  kitchen: '/kot',
  housekeeping: '/tasks',
};
