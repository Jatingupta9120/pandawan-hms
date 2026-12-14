/** Where an order/request comes from: "Room 104", "Garden T3" or a fallback. */
export function placeLabel(x: { roomNumber?: string; tableLabel?: string }, fallback = 'Staff'): string {
  if (x.roomNumber) return `Room ${x.roomNumber}`;
  if (x.tableLabel) return /^garden/i.test(x.tableLabel) ? x.tableLabel : `Garden ${x.tableLabel}`;
  return fallback;
}
