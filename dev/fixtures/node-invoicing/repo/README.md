# invoicing

Prints an invoice or credit note as text.

```bash
npm ci
npm run build
node dist/cli.js testdata/invoice.json
```

Amounts are whole cents everywhere in the code and in the input. Tax is calculated per invoice, not per line, and half a cent is rounded away from zero. Credit notes have negative quantities.
