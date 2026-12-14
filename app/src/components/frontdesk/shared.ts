// Front-desk helpers shared by the rooms, bookings, check-in and guest screens.
import { api, ApiError } from '@/lib/api';
import { isoDate } from '@/lib/dates';
import type { Reservation, ReservationStatus, Room, RoomBoardItem, RoomStatus } from '@/lib/types';

export const ROOMS_PATH = '/api/rooms';

/** Reservation statuses that block a room for their date range. */
export const ACTIVE_RES_STATUSES: readonly ReservationStatus[] = ['pending', 'booked', 'checked_in'];

export const RES_COLORS: Record<ReservationStatus, string> = {
  pending: '#F79009',
  booked: '#2E90FA',
  checked_in: '#12B76A',
  checked_out: '#98A2B3',
  cancelled: '#98A2B3',
};

/** Manual room status moves front desk may make (mirrors API.md). */
export const ROOM_MANUAL_MOVES: Partial<Record<RoomStatus, { to: RoomStatus; title: string }[]>> = {
  vacant: [{ to: 'maintenance', title: 'Put under maintenance' }],
  maintenance: [{ to: 'vacant', title: 'Back in service (vacant)' }],
  dirty: [{ to: 'vacant', title: 'Mark clean' }],
};

export function today(): string {
  return isoDate();
}

export function isValidDate(s: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(Date.parse(`${s}T00:00:00Z`));
}

export function errorMessage(e: unknown): string {
  return e instanceof ApiError ? e.message : String(e);
}

/** Distinct room types in board order. */
export function roomTypes(rooms: readonly Room[]): string[] {
  return [...new Set(rooms.map((r) => r.type))];
}

/** Does the reservation occupy the night of `date`? */
export function coversDate(r: Reservation, date: string): boolean {
  return r.checkInDate <= date && date < r.checkOutDate;
}

export function overlaps(a: { checkInDate: string; checkOutDate: string }, b: { checkInDate: string; checkOutDate: string }) {
  return a.checkInDate < b.checkOutDate && b.checkInDate < a.checkOutDate;
}

/** Rooms of the reservation's type with no clashing active reservation in `all`. */
export function freeRoomsFor(res: Reservation, rooms: readonly RoomBoardItem[], all: readonly Reservation[]): RoomBoardItem[] {
  const startsNow = res.checkInDate <= today();
  return rooms.filter(
    (room) =>
      room.type === res.roomType &&
      room.status !== 'maintenance' &&
      !(startsNow && room.status === 'occupied') &&
      !all.some(
        (o) => o.id !== res.id && o.roomId === room.id && ACTIVE_RES_STATUSES.includes(o.status) && overlaps(o, res),
      ),
  );
}

/** CAS room status change. Throws ApiError (409 when someone else moved it). */
export function patchRoomStatus(room: Room, to: RoomStatus) {
  return api.patch<Room>(`${ROOMS_PATH}/${room.id}`, { status: { from: room.status, to } });
}

export function patchReservation(res: Reservation, body: { to?: ReservationStatus; roomId?: number }) {
  return api.patch<Reservation>(`/api/reservations/${res.id}`, {
    ...(body.to ? { status: { from: res.status, to: body.to } } : {}),
    ...(body.roomId !== undefined ? { roomId: body.roomId } : {}),
  });
}
