# A broker file with the newest trades first cannot be imported

My broker sorts its export with the newest trades first. If the file holds a purchase and a later sale of the same share, the preview shows an error on the sale: "This would sell more than was held ... but held 0 ... Add the missing buy first". The import is refused, although the purchase is in the same file. With the rows in the opposite order the same file imports without errors.

**Expected:** the order of the rows in the file does not decide whether a sale is covered; the dates do. This also works when the purchase and the sale are on the same day. The preview still shows the rows in the order of the file. A sale that no purchase covers is still an error.
