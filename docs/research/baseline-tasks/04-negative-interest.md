# Interest that I paid is imported as interest that I received

My broker's file has a row of type INTEREST with the amount -25.50, because I paid interest. After the import, the radar has an interest income of 25.50, and the cash of the account is 51 too high.

**Expected:** paid interest lowers the cash by 25.50, or the row is skipped with a reason in the preview. It is never stored as income. Positive interest works as before. Check whether other types of income have the same problem when the amount is negative.
