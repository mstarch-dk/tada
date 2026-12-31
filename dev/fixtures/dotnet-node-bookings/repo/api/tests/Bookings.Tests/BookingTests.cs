namespace Bookings.Tests;

public class BookingTests
{
    private static Booking At(double from, double to, string room = "Blue") =>
        new(room, Day.AddHours(from), Day.AddHours(to), "Planning");

    private static readonly DateTime Day = new(2026, 3, 2, 0, 0, 0, DateTimeKind.Utc);

    [Theory]
    [InlineData(9, 10, false)]
    [InlineData(9, 10.5, true)]
    [InlineData(10, 11, true)]
    [InlineData(10.5, 12, true)]
    [InlineData(11, 12, false)]
    public void Overlaps_a_booking_from_ten_to_eleven(double from, double to, bool expected)
    {
        Assert.Equal(expected, At(from, to).Overlaps(At(10, 11)));
    }

    [Fact]
    public void Another_room_is_free()
    {
        Assert.False(At(10, 11, "Green").Overlaps(At(10, 11)));
    }

    [Theory]
    [InlineData(1, true)]
    [InlineData(8, true)]
    [InlineData(8.5, false)]
    [InlineData(0, false)]
    public void Can_last_up_to_eight_hours(double hours, bool expected)
    {
        Assert.Equal(expected, At(9, 9 + hours).Problem() is null);
    }

    [Fact(DisplayName = "A booking needs a title")]
    public void Title()
    {
        Assert.NotNull((At(9, 10) with { Title = " " }).Problem());
    }
}
