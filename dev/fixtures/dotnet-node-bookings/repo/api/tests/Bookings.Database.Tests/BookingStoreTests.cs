using Npgsql;

namespace Bookings.Database.Tests;

/// <summary>Each test works in a schema of its own, which is dropped after it.</summary>
public sealed class BookingStoreTests : IAsyncLifetime
{
    private static readonly DateTime Ten = new(2026, 3, 2, 10, 0, 0, DateTimeKind.Utc);
    private readonly string schema = "test_" + Guid.NewGuid().ToString("N");
    private NpgsqlDataSource? database;
    private BookingStore? store;

    private BookingStore Store => store!;

    public async Task InitializeAsync()
    {
        var address = Environment.GetEnvironmentVariable("DATABASE");
        Assert.False(string.IsNullOrEmpty(address), "DATABASE is not set; the tests need Postgres, see AGENTS.md");
        database = NpgsqlDataSource.Create(new NpgsqlConnectionStringBuilder(address) { SearchPath = schema });
        await using var command = database.CreateCommand($"CREATE SCHEMA {schema}");
        await command.ExecuteNonQueryAsync();
        store = new BookingStore(database);
        await store.CreateSchemaAsync();
    }

    public async Task DisposeAsync()
    {
        if (store is not null)
        {
            await using var command = database!.CreateCommand($"DROP SCHEMA {schema} CASCADE");
            await command.ExecuteNonQueryAsync();
        }
        if (database is not null)
        {
            await database.DisposeAsync();
        }
    }

    private static Booking At(int hours, string room = "Blue") =>
        new(room, Ten.AddHours(hours), Ten.AddHours(hours + 1), "Planning");

    [Fact]
    public async Task Lists_a_room_in_order()
    {
        Assert.True(await Store.AddAsync(At(2)));
        Assert.True(await Store.AddAsync(At(0)));
        Assert.True(await Store.AddAsync(At(0, "Green")));
        Assert.Equal([At(0), At(2)], await Store.OfRoomAsync("Blue"));
    }

    [Fact]
    public async Task Refuses_a_room_that_is_taken()
    {
        Assert.True(await Store.AddAsync(At(0)));
        Assert.False(await Store.AddAsync(At(0)));
        Assert.Single(await Store.OfRoomAsync("Blue"));
    }

    [Fact]
    public async Task Only_one_of_two_at_once_gets_the_room()
    {
        var added = await Task.WhenAll(Store.AddAsync(At(0)), Store.AddAsync(At(0)));
        Assert.Single(added, wasAdded => wasAdded);
    }
}
