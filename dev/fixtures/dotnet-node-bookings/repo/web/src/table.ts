import type { Booking } from "./api.ts";

const entities: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };

/** Makes text safe in HTML. */
export function escape(text: string): string {
  return text.replace(/[&<>"]/g, (character) => entities[character] ?? character);
}

/** The time of a booking in UTC: "2026-03-02 10:00–11:30". */
export function period(booking: Booking): string {
  const start = new Date(booking.start).toISOString();
  const end = new Date(booking.end).toISOString();
  const until = end.slice(0, 10) === start.slice(0, 10) ? end.slice(11, 16) : `${end.slice(0, 10)} ${end.slice(11, 16)}`;
  return `${start.slice(0, 10)} ${start.slice(11, 16)}–${until}`;
}

/** The bookings of a room as HTML. */
export function table(room: string, bookings: Booking[]): string {
  const rows = bookings.map((booking) => `<tr><td>${period(booking)}</td><td>${escape(booking.title)}</td></tr>`);
  const body = rows.length > 0 ? `<table>${rows.join("")}</table>` : "<p>No bookings.</p>";
  return `<h1>${escape(room)}</h1>${body}`;
}
