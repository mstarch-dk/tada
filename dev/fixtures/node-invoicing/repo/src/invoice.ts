import { formatCents, roundCents } from "./money.ts";

export interface Line {
  description: string;
  /** Negative on a credit note. */
  quantity: number;
  unitCents: number;
}

export interface Invoice {
  number: string;
  taxPercent: number;
  lines: Line[];
}

export interface Totals {
  net: number;
  tax: number;
  gross: number;
}

export function lineTotal(line: Line): number {
  return line.quantity * line.unitCents;
}

/** Tax is calculated on the net total, so line roundings do not add up. */
export function totals(invoice: Invoice): Totals {
  const net = invoice.lines.reduce((sum, line) => sum + lineTotal(line), 0);
  const tax = roundCents((net * invoice.taxPercent) / 100);
  return { net, tax, gross: net + tax };
}

/** Returns the lines with the largest amount first. */
export function largestFirst(lines: Line[]): Line[] {
  return lines.toSorted((a, b) => Math.abs(lineTotal(b)) - Math.abs(lineTotal(a)));
}

export function render(invoice: Invoice): string {
  const row = (label: string, cents: number) =>
    `${label.padEnd(24)}${formatCents(cents).padStart(12)}`;
  const { net, tax, gross } = totals(invoice);
  return [
    `Invoice ${invoice.number}`,
    ...largestFirst(invoice.lines).map((line) => row(line.description, lineTotal(line))),
    row("Net", net),
    row(`Tax ${invoice.taxPercent}%`, tax),
    row("Total", gross),
  ].join("\n");
}
