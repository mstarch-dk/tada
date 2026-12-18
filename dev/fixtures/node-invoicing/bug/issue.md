# Small credit notes look like invoices

A credit note for less than 1.00 is printed as a positive amount. This one gives the customer 0.50 back, but the text says they owe it:

```
Invoice 2026-0077
Price correction                0.50
Net                             0.50
Tax 0%                          0.00
Total                           0.50
```

The input has one line with quantity -1 and unitCents 50. Larger credit notes are printed correctly, for example -12.50.

**Expected:** `-0.50` on the line, the net amount and the total.
