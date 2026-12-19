# Dates in a file from the USA are read in two ways

I import a CSV file with dates in the American order, month first. One row is from `03/14/2025` and one from `03/04/2025`. The first becomes 14 March, the second becomes 3 April. The preview says nothing about it.

**Expected:** all dates in a column are read in the same order. If one date shows the order, such as `03/14/2025`, it holds for the whole column, so the second row is 4 March. If no date in the column shows the order, day first is used, as today. If the dates contradict each other, the preview says so instead of guessing.
