// API types. Mirrors internal/domain (Go) and docs/API.md — change those together.
// Money is always integer paise. Use formatINR() from lib/money to display.

export type Paise = number;

// ---- Status lists (single source of truth on the app side) ----
export const ROLES = ['owner', 'frontdesk', 'kitchen', 'housekeeping'] as const;
export type Role = (typeof ROLES)[number];

export const ROOM_STATUSES = ['vacant', 'occupied', 'dirty', 'maintenance'] as const;
export type RoomStatus = (typeof ROOM_STATUSES)[number];

export const RESERVATION_STATUSES = ['pending', 'booked', 'checked_in', 'checked_out', 'cancelled'] as const;
export type ReservationStatus = (typeof RESERVATION_STATUSES)[number];

export const RESERVATION_SOURCES = ['walkin', 'phone', 'direct_web', 'ota'] as const;
export type ReservationSource = (typeof RESERVATION_SOURCES)[number];

export const ORDER_STATUSES = ['new', 'preparing', 'ready', 'delivered', 'cancelled'] as const;
export type OrderStatus = (typeof ORDER_STATUSES)[number];
/** KOT state machine — mirrors domain.OrderTransitions. */
export const ORDER_TRANSITIONS: Partial<Record<OrderStatus, OrderStatus[]>> = {
  new: ['preparing', 'cancelled'],
  preparing: ['ready', 'cancelled'],
  ready: ['delivered'],
};

export const REQUEST_STATUSES = ['open', 'in_progress', 'done'] as const;
export type RequestStatus = (typeof REQUEST_STATUSES)[number];
export const REQUEST_TRANSITIONS: Partial<Record<RequestStatus, RequestStatus[]>> = {
  open: ['in_progress', 'done'],
  in_progress: ['done'],
};
export const REQUEST_TYPES = ['housekeeping', 'maintenance', 'towels', 'water', 'laundry', 'checkout_clean', 'other'] as const;
export type RequestType = (typeof REQUEST_TYPES)[number];

export const FOLIO_KINDS = ['room', 'food', 'service', 'banquet', 'discount'] as const;
export type FolioKind = (typeof FOLIO_KINDS)[number];

export const PAYMENT_MODES = ['cash', 'upi', 'card', 'bank', 'credit'] as const;
export type PaymentMode = (typeof PAYMENT_MODES)[number];

export const ID_TYPES = ['aadhaar', 'passport', 'dl', 'voter'] as const;
export type IdType = (typeof ID_TYPES)[number];

/** Compare-and-set status change body. */
export type Transition<S extends string> = { from: S; to: S };

// ---- Staff ----
export type Staff = { id: number; name: string; role: Role };

// ---- Rooms / front desk ----
export type Room = {
  id: number;
  number: string;
  type: string;
  tariffPaise: Paise;
  status: RoomStatus;
  dnd: boolean;
};

export type RoomBoardItem = Room & {
  stay?: { id: number; guestId: number; guestName: string; guestPhone: string; checkedInAt: string; adults: number };
  /** Reservation arriving today assigned to this room, if any. */
  arrival?: { reservationId: number; guestName: string };
  openRequests: number;
};

export type Reservation = {
  id: number;
  guestId: number;
  guestName: string;
  guestPhone: string;
  roomId?: number;
  roomNumber?: string;
  roomType: string;
  checkInDate: string;
  checkOutDate: string;
  adults: number;
  source: ReservationSource;
  status: ReservationStatus;
  note: string;
  createdAt: string;
};

export type NewReservation = {
  guestId: number;
  roomType: string;
  roomId?: number;
  checkInDate: string;
  checkOutDate: string;
  adults: number;
  source: ReservationSource;
  note?: string;
};

export type Stay = {
  id: number;
  roomId: number;
  roomNumber: string;
  guestId: number;
  guestName: string;
  reservationId?: number;
  tariffPaise: Paise;
  adults: number;
  status: 'active' | 'closed';
  checkedInAt: string;
  checkedOutAt?: string;
};

// ---- Guests ----
export type Guest = {
  id: number;
  name: string;
  phone: string;
  email: string;
  address: string;
  idType: IdType | '';
  idNumber: string;
  hasIdImage: boolean;
  gstin: string;
  createdAt: string;
};
export type NewGuest = Partial<Omit<Guest, 'id' | 'hasIdImage' | 'createdAt'>> & { name: string; phone: string };
export type GuestDetail = Guest & { stays: Stay[] };
export type OcrResult = { name: string; idType: IdType | ''; idNumber: string; address: string; rawText: string };

// ---- Menu / orders ----
export type MenuItem = { id: number; name: string; category: string; pricePaise: Paise; veg: boolean; available: boolean };
export type NewMenuItem = Omit<MenuItem, 'id'>;

export type OrderItem = { menuItemId: number; name: string; pricePaise: Paise; qty: number };
export type Order = {
  id: number;
  source: 'room' | 'garden' | 'staff';
  roomId?: number;
  roomNumber?: string;
  tableId?: number;
  tableLabel?: string;
  stayId?: number;
  status: OrderStatus;
  note: string;
  totalPaise: Paise;
  items: OrderItem[];
  createdAt: string;
  updatedAt: string;
};

// ---- Service requests ----
export type ServiceRequest = {
  id: number;
  roomId?: number;
  roomNumber?: string;
  tableId?: number;
  tableLabel?: string;
  type: RequestType;
  note: string;
  status: RequestStatus;
  assignedTo?: number;
  assignedName?: string;
  createdAt: string;
  updatedAt: string;
};

// ---- Billing ----
export type FolioLine = {
  id: number;
  stayId: number;
  ref: string;
  kind: FolioKind;
  description: string;
  amountPaise: Paise;
  gstRateBp: number;
  hsnSac: string;
  createdAt: string;
};
export type SlabTotal = { rateBp: number; taxablePaise: Paise; cgstPaise: Paise; sgstPaise: Paise };
export type Totals = { subtotalPaise: Paise; cgstPaise: Paise; sgstPaise: Paise; totalPaise: Paise; slabs: SlabTotal[] };
/** pendingLines: room nights check-out will post (active stays); totals include them. */
export type Folio = { lines: FolioLine[]; pendingLines?: FolioLine[]; totals: Totals };

export type InvoiceSummary = {
  id: number;
  number: string;
  stayId?: number;
  banquetId?: number;
  billToName: string;
  totalPaise: Paise;
  paymentMode: PaymentMode;
  createdAt: string;
};
export type Invoice = InvoiceSummary & {
  billToGstin: string;
  subtotalPaise: Paise;
  cgstPaise: Paise;
  sgstPaise: Paise;
  lines: FolioLine[];
  slabs: SlabTotal[];
};

export type Banquet = {
  id: number;
  customerName: string;
  customerPhone: string;
  customerGstin: string;
  eventDate: string;
  hallPaise: Paise;
  plates: number;
  perPlatePaise: Paise;
  extrasPaise: Paise;
  status: 'booked' | 'billed' | 'cancelled';
  invoiceId?: number;
  createdAt: string;
};
export type NewBanquet = Omit<Banquet, 'id' | 'status' | 'invoiceId' | 'createdAt'>;

// ---- Booking / QR / reports ----
export type Availability = { roomType: string; tariffPaise: Paise; available: number };
export type QrCode = { kind: 'room' | 'garden'; label: string; token: string; url: string };
export type TodayReport = {
  date: string;
  rooms: { total: number; occupied: number; vacant: number; dirty: number; maintenance: number };
  arrivals: number;
  departures: number;
  pendingWebBookings: number;
  openOrders: number;
  openRequests: number;
  revenueTodayPaise: Paise;
  invoicesToday: number;
};

// ---- Audit ----
export type AuditEntry = {
  id: number;
  staffId?: number;
  staffName: string;
  action: string;
  entity: string;
  entityId: number;
  detail: unknown;
  createdAt: string;
};

// ---- Live ----
export type LiveTopic = 'orders' | 'requests' | 'rooms';
export type LiveEvent = { topic: LiveTopic; type: string; data: unknown };

/** Public booking widget body (POST /api/public/bookings). */
export type PublicBooking = {
  name: string;
  phone: string;
  email?: string;
  roomType: string;
  checkInDate: string;
  checkOutDate: string;
  adults: number;
  note?: string;
};
