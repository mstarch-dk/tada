import { fetchBookings } from "./api.ts";
import { table } from "./table.ts";

const room = new URLSearchParams(location.search).get("room") ?? "Blue";
document.body.innerHTML = table(room, await fetchBookings(room, fetch));
