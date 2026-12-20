import { buildLocale } from '../../shared/format-count';

const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB'] as const;

/**
 * A size in bytes in binary units, one decimal from KiB up, with the decimal mark of the locale (`47.1 KiB`, German `47,1 KiB`);
 * the unit is not translated. The locale is the build's unless given.
 */
export function formatSize(bytes: number, locale: string = buildLocale()): string {
  return inUnits(bytes, locale, () => 1);
}

/**
 * A size somebody else rounded ("19GB" on ollama.com), as `about 18 GiB` (German `ca. 18 GiB`), without a decimal from 10 up, so it never
 * reads as exact (formats/ollama.md Q-OLL-73).
 */
export function formatApproxSize(bytes: number, locale: string = buildLocale()): string {
  const size = inUnits(bytes, locale, (value) => (value < 10 ? 1 : 0));
  return $localize`:@@size.about:about ${size}:size:`;
}

function inUnits(bytes: number, locale: string, decimals: (value: number) => number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit++;
  }
  if (unit === 0) return `${value}\u00a0B`;
  const digits = decimals(value);
  const number = new Intl.NumberFormat(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false }).format(value);
  return `${number}\u00a0${UNITS[unit]}`;
}
