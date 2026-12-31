/** A booking as the API returns it, with times such as "2026-03-02T10:00:00Z". */
export interface Booking {
  room: string;
  start: string;
  end: string;
  title: string;
}

/** Gets the bookings of a room, the first one first. */
export async function fetchBookings(room: string, get: (url: string) => Promise<Response>): Promise<Booking[]> {
  const response = await get(`/rooms/${encodeURIComponent(room)}/bookings`);
  if (!response.ok) {
    throw new Error(`the API answered ${response.status}`);
  }
  return (await response.json()) as Booking[];
}
