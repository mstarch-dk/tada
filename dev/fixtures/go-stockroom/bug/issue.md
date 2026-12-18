# Last items missing from the reorder report

The report leaves out items at the end of the list. We have 23 items that are low on stock, but with 20 items per page it prints one page and stops:

```
$ stockroom -threshold 5 -page-size 20 stock.csv
Page 1 of 1
...
```

The last three items are never shown. With 40 low items we get two full pages and nothing is missing. When only a few items are low, the report is empty.

**Expected:** every item at or below the threshold is in the report; the last page may be shorter than the others.
