# bookings

Who has which room, and when. A room can be booked for up to eight hours, and not twice at the same time.

```bash
make install build
DATABASE='Host=localhost;Username=postgres;Password=bookings' dotnet run --project api/src/Bookings
curl -i localhost:5000/bookings --json '{"room": "Blue", "start": "2026-03-02T10:00:00Z", "end": "2026-03-02T11:00:00Z", "title": "Planning"}'
curl localhost:5000/rooms/Blue/bookings
```

`web/` is the page that shows the bookings of a room, such as `/?room=Blue`. A web server has to serve it at the same address as the API.
