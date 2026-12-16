import { formatSize } from '../../features/packages/format-size';
import { Tone } from '../../features/settings/storage/storage-model';
import type { WritableSignal } from '@angular/core';
import type { FillField } from '../agent-fill-map';

/**
 * Pure helpers of the storage quotas on the screens (storage.md R-STOR-029, R-STOR-049): the share a gross size takes of a quota, its
 * tone, the figure "12.4 MiB of 50.0 GiB" and its exact form, and the size field's units. The admission is the server's; nothing here
 * decides whether an upload is refused, only how the figures the API answers are shown.
 */

/** The share of a quota from which a project or a repository is near it: the warning tone and the repository page's line. */
export const QUOTA_NEAR = 0.8;

/** The share of a quota, 0 and up (above 1 when the quota was lowered below what is held); 0 for a quota of no bytes. */
export function quotaRatio(used: number, quota: number): number {
  return quota > 0 ? used / quota : 0;
}

/** The meter's tone: neutral below 80 %, the warning from 80 %, the danger at 100 % and above; never green (B.14). */
export function quotaTone(ratio: number): Tone {
  if (ratio >= 1) return 'bad';
  if (ratio >= QUOTA_NEAR) return 'warn';
  return 'neutral';
}

/** The share as a whole percent, rounded down, so that 99.6 % is never "100 %" while an upload still fits; above 100 when over. */
export function quotaPercent(ratio: number): number {
  if (ratio <= 0) return 0;
  return Math.max(1, Math.floor(ratio * 100));
}

/** "12.4 MiB of 50.0 GiB". */
export function quotaFigure(used: number, quota: number): string {
  return $localize`:@@quota.figure:${formatSize(used)}:used: of ${formatSize(quota)}:quota:`;
}

/** "12.4 MiB of 50.0 GiB, 25 %": the figure with its share, the tooltip of a list's cell and the meter's name. */
export function quotaTitle(used: number, quota: number): string {
  const percent = quotaPercent(quotaRatio(used, quota));
  return $localize`:@@quota.title:${formatSize(used)}:used: of ${formatSize(quota)}:quota:, ${percent}:percent:\u00a0%`;
}

/** The units the size field offers; a quota is at least 1 MiB, so there is no smaller one. */
export const SIZE_UNITS = ['MiB', 'GiB', 'TiB'] as const;
export type SizeUnit = (typeof SIZE_UNITS)[number];

const UNIT_BYTES: Readonly<Record<SizeUnit, number>> = { MiB: 1024 ** 2, GiB: 1024 ** 3, TiB: 1024 ** 4 };

/** The smallest quota the API takes: 1 MiB. */
export const QUOTA_MIN_BYTES = 1024 ** 2;

/** A size as the field shows it: in the largest unit it is a whole or a short decimal in, the decimal mark of the locale. */
export function sizeFieldOf(bytes: number | null | undefined, locale: string): { readonly text: string; readonly unit: SizeUnit } {
  if (bytes === null || bytes === undefined || bytes <= 0) return { text: '', unit: 'GiB' };
  const exact = (u: SizeUnit): boolean => {
    const thousandths = (bytes / UNIT_BYTES[u]) * 1000;
    return Math.abs(thousandths - Math.round(thousandths)) < 1e-6;
  };
  const unit = [...SIZE_UNITS].reverse().find((u) => bytes >= UNIT_BYTES[u] && exact(u)) ?? 'MiB';
  const value = bytes / UNIT_BYTES[unit];
  const text = new Intl.NumberFormat(locale, { maximumFractionDigits: 3, useGrouping: false }).format(value);
  return { text, unit };
}

/** What the size field holds: `null` for an empty field (no quota), the bytes, or the reason it holds no size. */
export type SizeRead = { readonly ok: true; readonly bytes: number | null } | { readonly ok: false; readonly error: string };

/** Reads the field: a number with a dot or a comma, in its unit, rounded to whole bytes; at least 1 MiB; empty is none. */
export function readSizeField(text: string, unit: SizeUnit): SizeRead {
  const t = text.trim().replace(',', '.');
  if (t === '') return { ok: true, bytes: null };
  const value = /^\d+(\.\d+)?$/.test(t) ? Number(t) : NaN;
  const bytes = Math.round(value * UNIT_BYTES[unit]);
  if (!Number.isFinite(bytes) || bytes < QUOTA_MIN_BYTES || bytes > Number.MAX_SAFE_INTEGER) {
    return { ok: false, error: $localize`:@@quota.field.invalid:Enter a size of at least 1\u00a0MiB, or leave the field empty for no quota.` };
  }
  return { ok: true, bytes };
}

/**
 * The assistant's fill of a size field (R-AGENT-011): the quota in bytes, at least 1 MiB, shown in the largest unit that holds it
 * exactly; `open` opens the section the field stands in.
 */
export function quotaFill(text: WritableSignal<string>, unit: WritableSignal<SizeUnit>, locale: string, open?: () => void): FillField {
  return {
    read: () => {
      const r = readSizeField(text(), unit());
      return r.ok ? r.bytes : null;
    },
    write: (v) => {
      if (typeof v !== 'number' || !Number.isInteger(v) || v < QUOTA_MIN_BYTES || v > Number.MAX_SAFE_INTEGER) return 'a whole number of bytes, at least 1 MiB (1048576)';
      open?.();
      const f = sizeFieldOf(v, locale);
      text.set(f.text);
      unit.set(f.unit);
      return null;
    },
  };
}
