# The same room was booked twice

The room Blue was booked from 10:00 to 11:00. Then somebody booked it from 09:00 to 12:00, and the API accepted that:

```
$ curl -i localhost:5000/bookings --json '{"room": "Blue", "start": "2026-03-02T09:00:00Z", "end": "2026-03-02T12:00:00Z", "title": "Workshop"}'
HTTP/1.1 201 Created
```

Both are now on the page of the room. A booking from 10:30 to 12:00 is refused, as it should be.

**Expected:** `409 Conflict`, as for every other booking at a time when the room is taken.
