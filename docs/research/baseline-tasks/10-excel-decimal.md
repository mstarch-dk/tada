# An ambiguous number in an Excel file is read without a warning

I import an Excel file where the quantity is stored as the text `1.234` and the price is a real number. The text can mean 1234 or 1.234. The radar reads it as 1.234 and says nothing. In a CSV file where nothing else shows the decimal mark, the preview warns that the value is ambiguous.

**Expected:** the same warning for the Excel file. Cells that Excel stores as real numbers are not ambiguous themselves, and say nothing about how the text cells are written. Text cells that do show the decimal mark still count.
