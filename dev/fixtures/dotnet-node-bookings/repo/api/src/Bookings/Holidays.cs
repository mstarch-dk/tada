namespace Bookings;

/// <summary>A failure that may go away by itself.</summary>
public class UnavailableException(string message) : Exception(message);

/// <summary>The days on which nobody can book, from a remote calendar.</summary>
public static class Holidays
{
    /// <summary>How often FetchAsync tries before it gives up.</summary>
    public const int MaxAttempts = 3;

    /// <summary>
    /// Calls get until it succeeds, at most MaxAttempts times. It tries again only
    /// after an UnavailableException.
    /// </summary>
    public static async Task<IReadOnlyList<DateOnly>> FetchAsync(Func<Task<IReadOnlyList<DateOnly>>> get)
    {
        for (var attempt = 1; ; attempt++)
        {
            try
            {
                return await get();
            }
            catch (UnavailableException) when (attempt < MaxAttempts)
            {
            }
        }
    }
}
