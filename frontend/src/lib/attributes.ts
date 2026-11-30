// Free-form item attributes as editable rows of a key and JSON text.
import type { Attributes, JsonValue } from '../api/types';

/** One attribute being edited; value is JSON text. */
export interface AttributeRow {
  key: number;
  name: string;
  value: string;
}

let nextRowKey = 0;

/** A new, empty row. */
export const nextAttributeRow = (): AttributeRow => ({ key: nextRowKey++, name: '', value: '' });

/** Editable rows for attrs, sorted by key. */
export function attributeRows(attrs: Attributes = {}): AttributeRow[] {
  return Object.keys(attrs)
    .sort()
    .map((name) => ({ key: nextRowKey++, name, value: JSON.stringify(attrs[name]) }));
}

/** Client-side problems of one row, as translation keys. */
export interface RowProblems {
  name?: 'attributes.duplicateKey' | 'attributes.keyRequired' | 'attributes.keySpaces';
  value?: 'attributes.invalidJson';
}

/** Checks rows; fully empty rows are ignored. */
export function checkRows(rows: AttributeRow[]): Map<number, RowProblems> {
  const problems = new Map<number, RowProblems>();
  const seen = new Set<string>();

  for (const row of rows) {
    if (row.name === '' && row.value.trim() === '') continue;

    const p: RowProblems = {};
    if (row.name === '') p.name = 'attributes.keyRequired';
    else if (row.name !== row.name.trim()) p.name = 'attributes.keySpaces';
    else if (seen.has(row.name)) p.name = 'attributes.duplicateKey';
    seen.add(row.name);

    try {
      JSON.parse(row.value);
    } catch {
      p.value = 'attributes.invalidJson';
    }

    if (p.name || p.value) problems.set(row.key, p);
  }

  return problems;
}

/** The attributes rows describe, or null while any row is invalid. */
export function rowsToAttributes(rows: AttributeRow[]): Attributes | null {
  if (checkRows(rows).size > 0) return null;

  const out: Attributes = {};
  for (const row of rows) {
    if (row.name === '' && row.value.trim() === '') continue;
    out[row.name] = JSON.parse(row.value) as JsonValue;
  }

  return out;
}

/** Whether a value is laid out over the full width (objects and arrays). */
export const isWideValue = (value: JsonValue) => typeof value === 'object' && value !== null;
