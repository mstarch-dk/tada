# Show the end of waiting periods in the calendar

Two kinds of trading rules make me wait: "No buying back soon after a sale" (`no_rebuy_within`) and "Sell cooling-off" (`sell_cooling`). Nothing tells me when the wait is over.

**Add to the calendar** (`uv run radar calendar`, its JSON, and the API behind the calendar page):

1. For each active `no_rebuy_within` rule and each share sold within its number of days: an item on the first day that the rule allows buying it again.
2. For each active `sell_cooling` rule whose limit is reached by the sales of the last days: an item on the first day when enough of those sales are outside the period.
3. Each item says which rule it comes from. The dates agree with what `uv run radar rules check` says on the day before and on the day itself.
4. The scope of a rule is respected, and the calendar's selection of portfolios and number of days apply.
5. Without such rules or sales the calendar is unchanged.

If the calendar page needs a change to show the new items, use its existing style. Do not design a new layout.
