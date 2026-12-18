#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { type Invoice, render } from "./invoice.ts";

const path = process.argv[2];
if (path === undefined) {
  console.error("usage: invoicing invoice.json");
  process.exit(2);
}
console.log(render(JSON.parse(readFileSync(path, "utf8")) as Invoice));
