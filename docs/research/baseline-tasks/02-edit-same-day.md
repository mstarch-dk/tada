# A purchase that was sold the same day cannot be edited

1. Add a purchase of 10 shares.
2. Add a sale of the same 10 shares on the same date.
3. Edit the purchase, for example to add a fee.

The edit is refused: "This would sell more than was held in this portfolio at that date (sold 10 ... but held 0 ...)".

**Expected:** the edit is saved. Nothing about the position has changed, only the fee. An edit that really leaves too few shares for a later sale must still be refused, such as lowering the quantity.
