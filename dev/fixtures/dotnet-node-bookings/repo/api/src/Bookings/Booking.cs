namespace Bookings;

/// <summary>A room that is taken from Start until End, in UTC. End itself is free again.</summary>
public record Booking(string Room, DateTime Start, DateTime End, string Title)
{
    public static readonly TimeSpan Longest = TimeSpan.FromHours(8);

    /// <summary>Says what is wrong with the booking by itself, or null.</summary>
    public string? Problem()
    {
        if (string.IsNullOrWhiteSpace(Room) || string.IsNullOrWhiteSpace(Title))
        {
            return "A room and a title are required.";
        }
        if (End <= Start)
        {
            return "The end must be after the start.";
        }
        return End - Start > Longest ? $"A booking can last {Longest.TotalHours} hours." : null;
    }

    /// <summary>Says whether both need the same room at the same time.</summary>
    public bool Overlaps(Booking other) =>
        Room == other.Room && (other.Has(Start) || (End > other.Start && End <= other.End));

    private bool Has(DateTime time) => Start <= time && time < End;
}
