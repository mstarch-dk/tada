using Npgsql;

namespace Bookings;

/// <summary>All access to the database.</summary>
public class BookingStore(NpgsqlDataSource database)
{
    public async Task CreateSchemaAsync()
    {
        using var file = typeof(BookingStore).Assembly.GetManifestResourceStream("schema.sql")!;
        using var reader = new StreamReader(file);
        await using var command = database.CreateCommand(await reader.ReadToEndAsync());
        await command.ExecuteNonQueryAsync();
    }

    /// <summary>Returns the bookings of a room, the first one first.</summary>
    public async Task<List<Booking>> OfRoomAsync(string room)
    {
        await using var connection = await database.OpenConnectionAsync();
        return await OfRoomAsync(connection, room);
    }

    /// <summary>Adds a booking, or returns false when the room is taken.</summary>
    public async Task<bool> AddAsync(Booking booking)
    {
        await using var connection = await database.OpenConnectionAsync();
        await using var transaction = await connection.BeginTransactionAsync();
        // Two requests at once must not both find the room free.
        await using (var wait = new NpgsqlCommand("SELECT pg_advisory_xact_lock(hashtext($1))", connection))
        {
            wait.Parameters.AddWithValue(booking.Room);
            await wait.ExecuteNonQueryAsync();
        }
        if ((await OfRoomAsync(connection, booking.Room)).Any(booking.Overlaps))
        {
            return false;
        }
        await using var insert = new NpgsqlCommand("INSERT INTO bookings (room, starts_at, ends_at, title) VALUES ($1, $2, $3, $4)", connection);
        insert.Parameters.AddWithValue(booking.Room);
        insert.Parameters.AddWithValue(booking.Start);
        insert.Parameters.AddWithValue(booking.End);
        insert.Parameters.AddWithValue(booking.Title);
        await insert.ExecuteNonQueryAsync();
        await transaction.CommitAsync();
        return true;
    }

    private static async Task<List<Booking>> OfRoomAsync(NpgsqlConnection connection, string room)
    {
        await using var select = new NpgsqlCommand("SELECT room, starts_at, ends_at, title FROM bookings WHERE room = $1 ORDER BY starts_at", connection);
        select.Parameters.AddWithValue(room);
        await using var row = await select.ExecuteReaderAsync();
        var bookings = new List<Booking>();
        while (await row.ReadAsync())
        {
            bookings.Add(new Booking(row.GetString(0), row.GetDateTime(1), row.GetDateTime(2), row.GetString(3)));
        }
        return bookings;
    }
}
