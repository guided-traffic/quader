import type { Schema } from '../api/types';

/** A format's key as the API's enums name it; `TestR_ARCH_010_PerClassFormatEnums` holds the enums to the format registry. */
export type FormatName = Schema<'FormatName'>;
/** A format with the class `remote`, the one an upstream's words are about. */
export type RemoteFormatName = Schema<'RemoteFormatName'>;
/** A format with the class `virtual`. */
export type VirtualFormatName = Schema<'VirtualFormatName'>;

/**
 * The value of `format` in a table that names every format of its enum, so that a new format fails the build until each such table
 * says its value. Which formats exist is still the server's to say (FMT-001); `fallback` answers a key the enum does not know.
 */
export function perFormat<K extends string, T>(table: Readonly<Record<K, T>>, format: string | null | undefined, fallback: T): T {
  return format != null && Object.hasOwn(table, format) ? table[format as K] : fallback;
}

/**
 * The `default` of a switch over a format's key that names every format of the enum (where a table would call `$localize` before a
 * test's translations load): `format` is `never` there, so a new format fails the build until the switch names it.
 */
export function unnamedFormat(format: never): void {
  void format;
}
