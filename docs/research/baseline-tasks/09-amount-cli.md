# `radar rules check` reads 20.000 as 20

`uv run radar rules check buy S4 20.000` checks a purchase of 20 DKK. I meant 20,000 DKK, which is how the command itself writes the amount. `20k` and `abc` end with a Python traceback.

**Expected:** amounts are read as in `radar propose`, so `20.000` and `20k` both mean 20,000 DKK. Something that is not an amount gives a short error message. For a sale, a fraction such as `0.25` still means a quarter of the position.
