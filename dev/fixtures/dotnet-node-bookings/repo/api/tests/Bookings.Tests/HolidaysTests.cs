using System.Globalization;

namespace Bookings.Tests;

public class HolidaysTests
{
    private static readonly IReadOnlyList<DateOnly> Days = [new(2026, 12, 25)];

    /// <summary>
    /// Returns a calendar that is unavailable for the first few calls. How many
    /// depends on how busy it is, which FLAKY_SEED simulates (default 0).
    /// </summary>
    private static Func<Task<IReadOnlyList<DateOnly>>> BusyCalendar()
    {
        var seed = Environment.GetEnvironmentVariable("FLAKY_SEED");
        var refusals = string.IsNullOrEmpty(seed) ? 0 : uint.Parse(seed, CultureInfo.InvariantCulture) % 4;
        return () => refusals-- > 0 ? throw new UnavailableException("calendar unavailable") : Task.FromResult(Days);
    }

    [Fact]
    public async Task Fetches_from_a_busy_calendar()
    {
        Assert.Equal(Days, await Holidays.FetchAsync(BusyCalendar()));
    }

    [Fact]
    public async Task Does_not_repeat_permanent_errors()
    {
        var calls = 0;
        await Assert.ThrowsAsync<UnauthorizedAccessException>(() => Holidays.FetchAsync(() =>
        {
            calls++;
            throw new UnauthorizedAccessException();
        }));
        Assert.Equal(1, calls);
    }
}
