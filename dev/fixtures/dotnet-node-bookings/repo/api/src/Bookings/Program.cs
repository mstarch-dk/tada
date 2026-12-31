using Bookings;
using Npgsql;

var builder = WebApplication.CreateBuilder(args);
var address = builder.Configuration["DATABASE"]
    ?? throw new InvalidOperationException("DATABASE is not set, see AGENTS.md");
builder.Services.AddSingleton(NpgsqlDataSource.Create(address));
builder.Services.AddSingleton<BookingStore>();

var app = builder.Build();
await app.Services.GetRequiredService<BookingStore>().CreateSchemaAsync();

app.MapGet("/rooms/{room}/bookings", (string room, BookingStore store) => store.OfRoomAsync(room));
app.MapPost("/bookings", async (Booking booking, BookingStore store) =>
{
    booking = booking with { Start = booking.Start.ToUniversalTime(), End = booking.End.ToUniversalTime() };
    if (booking.Problem() is { } problem)
    {
        return Results.BadRequest(problem);
    }
    return await store.AddAsync(booking) ? Results.Created() : Results.Conflict("The room is taken.");
});
app.Run();
