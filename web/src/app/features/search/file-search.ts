import { FileSearchQuery, FileSort } from '../../api/search-api';
import { SHORT_SEARCH_MAX, characters } from '../../shared/ui/search-text';

/**
 * The parameters of the tab **Files** in the results page's address (R-UI-015, R-API-028): each is one field of the drawer and one
 * parameter of the file search, named as the API names it. The dates are days (`2026-12-06`) in the reader's time zone, as a date field
 * gives them; `fileQuery` turns them into the API's times.
 */
export interface FileFilters {
  readonly pathGlob: string;
  /** A property the file holds, `key=value` (R-API-028's `property`); '' for none. */
  readonly property: string;
  readonly repository: readonly string[];
  readonly project: string;
  readonly format: readonly string[];
  readonly createdFrom: string;
  readonly createdTo: string;
  readonly modifiedFrom: string;
  readonly modifiedTo: string;
  readonly lastDownloadedFrom: string;
  readonly lastDownloadedTo: string;
  readonly notDownloadedSince: string;
}

export const NO_FILE_FILTERS: FileFilters = {
  pathGlob: '',
  property: '',
  repository: [],
  project: '',
  format: [],
  createdFrom: '',
  createdTo: '',
  modifiedFrom: '',
  modifiedTo: '',
  lastDownloadedFrom: '',
  lastDownloadedTo: '',
  notDownloadedSince: '',
};

/** The date parameters of `FileFilters`, in the order the drawer shows them. */
export const FILE_DATE_KEYS = [
  'createdFrom',
  'createdTo',
  'modifiedFrom',
  'modifiedTo',
  'lastDownloadedFrom',
  'lastDownloadedTo',
  'notDownloadedSince',
] as const;
export type FileDateKey = (typeof FILE_DATE_KEYS)[number];

/** The keys of `FileFilters` as parameters of the address: every one of them, so that **Clear all** can set each to null. */
export const FILE_FILTER_KEYS: readonly (keyof FileFilters)[] = Object.keys(NO_FILE_FILTERS) as (keyof FileFilters)[];

const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** A day of a date field, or '' for anything else: an address typed by hand does not reach the API as a malformed time. */
export function dayOf(value: string | undefined): string {
  return value !== undefined && DAY.test(value) && !Number.isNaN(new Date(`${value}T00:00:00`).getTime()) ? value : '';
}

/** The start of a day in the reader's time zone, as RFC 3339 with its offset. */
export function startOfDay(day: string): string {
  return rfc3339(new Date(`${day}T00:00:00`));
}

/** The start of the day after: the end of a range whose last day is included (the API's ranges are `[from, to)`, R-API-011). */
export function endOfDay(day: string): string {
  const d = new Date(`${day}T00:00:00`);
  d.setDate(d.getDate() + 1);
  return rfc3339(d);
}

function rfc3339(d: Date): string {
  const pad = (n: number): string => String(Math.abs(n)).padStart(2, '0');
  const offset = -d.getTimezoneOffset();
  const zone = offset === 0 ? 'Z' : `${offset > 0 ? '+' : '-'}${pad(Math.trunc(offset / 60))}:${pad(offset % 60)}`;
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}${zone}`;
}

const HEX = /^[0-9a-f]+$/i;
const BASE64 = /^[A-Za-z0-9+/]+={0,2}$/;

/**
 * Whether a text is a checksum in one of the forms the file search takes (R-API-028, `parseChecksum` of search_items_api.go): 32, 40, 64
 * or 128 hexadecimal digits in either case, `sha256:<hex>`, or an npm integrity `sha512-<base64>` (88 characters of base64) or
 * `sha1-<base64>` (28). Such a text in the top bar searches by content, any other by name.
 */
export function isChecksum(text: string): boolean {
  const s = text.trim();
  if (s.startsWith('sha256:')) return s.length === 7 + 64 && HEX.test(s.slice(7));
  if (s.startsWith('sha512-')) return s.length === 7 + 88 && BASE64.test(s.slice(7));
  if (s.startsWith('sha1-')) return s.length === 5 + 28 && BASE64.test(s.slice(5));
  return HEX.test(s) && [32, 40, 64, 128].includes(s.length);
}

/** Whether a text is longer than a file's name is searched by (Q-UI-2626); the other tabs of the results take it. */
export function nameTooLong(term: string): boolean {
  return !isChecksum(term) && characters(term.trim()) > SHORT_SEARCH_MAX;
}

/** The orders a reader picks by a column's header (Q-API-503); `relevance`, the ladder, is the default and no parameter. */
export function fileSortOf(value: string | undefined): FileSort {
  return value === 'name' || value === 'modifiedAt' || value === '-modifiedAt' ? value : 'relevance';
}

/**
 * The file search's parameters for the top bar's text and the drawer's filters (R-UI-015): a checksum's text as `checksum`, any other
 * of 2 characters or more as `name`. Null when nothing could select the files (no name, no checksum, no path, no property): the tab
 * then asks for one instead of sending what the server answers with `filter_required`; null too for a name longer than the search takes
 * (`nameTooLong`). Whether a glob is selective the server decides
 * (Q-API-503); a property selects by itself.
 */
export function fileQuery(term: string, filters: FileFilters, sort: FileSort): FileSearchQuery | null {
  const text = term.trim();
  if (nameTooLong(text)) return null;
  const checksum = text !== '' && isChecksum(text);
  const name = !checksum && text.length >= 2 ? text : undefined;
  const pathGlob = filters.pathGlob.trim();
  const property = filters.property.trim();
  if (!checksum && name === undefined && pathGlob === '' && property === '') return null;
  const from = (day: string): string | undefined => (day ? startOfDay(day) : undefined);
  const to = (day: string): string | undefined => (day ? endOfDay(day) : undefined);
  return {
    ...(name !== undefined ? { name } : {}),
    ...(checksum ? { checksum: text } : {}),
    ...(pathGlob ? { pathGlob } : {}),
    ...(property ? { property: [property] } : {}),
    ...(filters.repository.length > 0 ? { repository: filters.repository } : {}),
    ...(filters.project ? { project: filters.project } : {}),
    ...(filters.format.length > 0 ? { format: filters.format } : {}),
    createdFrom: from(filters.createdFrom),
    createdTo: to(filters.createdTo),
    modifiedFrom: from(filters.modifiedFrom),
    modifiedTo: to(filters.modifiedTo),
    lastDownloadedFrom: from(filters.lastDownloadedFrom),
    lastDownloadedTo: to(filters.lastDownloadedTo),
    // "Not downloaded since" a day: never, or before that day began.
    notDownloadedSince: from(filters.notDownloadedSince),
    // A name sorts by the ladder without a parameter; the name's order is the default without one (Q-API-503).
    ...(sort !== 'relevance' ? { sort } : {}),
  };
}

/** The folder a file lies in, '' for the root of its repository. */
export function folderOf(path: string): string {
  const i = path.lastIndexOf('/');
  return i < 0 ? '' : path.slice(0, i);
}
