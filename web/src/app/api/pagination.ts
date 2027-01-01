/** The envelope of every list endpoint (R-API-010). */
export interface Page<T> {
  readonly items: readonly T[];
  /** Opaque; null on the last page. */
  readonly nextCursor: string | null;
  /** Present only where the endpoint accepts `includeTotal=true`. */
  readonly total?: number;
  /** The list is there and this application does not hold it: a Bastion's catalogue left it out (bastion.md R-BAS-104). It has no items. */
  readonly leftOut?: boolean;
}

/** Default and maximum page size (R-API-010, `api.page_size_*`). */
export const DEFAULT_PAGE_LIMIT = 50;
export const MAX_PAGE_LIMIT = 500;

/** Fetches one page; `cursor` is null for the first. */
export type PageFetcher<T> = (cursor: string | null, limit: number) => Promise<Page<T>>;

/**
 * The most requests one page of a list takes (R-API-010): a page may be short, even empty, while its cursor is set (a list by content
 * whose read budget ended, Q-API-432), and a list reads on until it has its page or the list ends, but never more than this often. A
 * list that stops at the bound keeps its cursor: **Load more** goes on from there.
 */
export const READ_ON_REQUESTS = 8;

/**
 * Walks from the first page to the last and returns every item. The cursor is never inspected
 * (R-API-010: opaque); a repeated cursor ends the walk with an error so that a misbehaving
 * server cannot make the UI loop forever.
 */
export async function collectAll<T>(fetchPage: PageFetcher<T>, limit: number = MAX_PAGE_LIMIT): Promise<T[]> {
  return (await collectList(fetchPage, limit)).items;
}

/** `collectAll` with whether the application holds the list (`Page.leftOut`). */
export async function collectList<T>(fetchPage: PageFetcher<T>, limit: number = MAX_PAGE_LIMIT): Promise<{ items: T[]; leftOut: boolean }> {
  const items: T[] = [];
  const seen = new Set<string>();
  let cursor: string | null = null;
  let leftOut = false;
  do {
    const page: Page<T> = await fetchPage(cursor, limit);
    leftOut ||= page.leftOut ?? false;
    items.push(...page.items);
    cursor = page.nextCursor;
    if (cursor !== null) {
      if (seen.has(cursor)) throw new Error('pagination: the server repeated a cursor');
      seen.add(cursor);
    }
  } while (cursor !== null);
  return { items, leftOut };
}

/** The identifier of a list's item, unique among its items: what the template tracks the item's row by. */
export type ItemKey<T> = (item: T) => string;

/**
 * Adds the items of a page to the items read so far, each once by its key (R-API-010): an item whose sort key changed between two
 * reads (a package's last update, a finding's status) can move past the cursor and come again on a later page; it replaces its
 * earlier copy in place, with the later read's values, and is not added twice. `at` holds each key's index in `items` and is kept
 * with it. Answers the number of items added.
 */
export function mergePage<T>(items: T[], at: Map<string, number>, page: readonly T[], key: ItemKey<T>): number {
  let added = 0;
  for (const item of page) {
    const k = key(item);
    const i = at.get(k);
    if (i !== undefined) {
      items[i] = item;
      continue;
    }
    at.set(k, items.length);
    items.push(item);
    added++;
  }
  return added;
}

/** The items shown with a next page's items after them, each once by `key` (`mergePage`): the **Load more** of a list of its own. */
export function appendPage<T>(shown: readonly T[], page: readonly T[], key: ItemKey<T>): T[] {
  const items = [...shown];
  mergePage(items, new Map(items.map((item, i) => [key(item), i] as const)), page, key);
  return items;
}

/**
 * Accumulating list for a "Load more" button (R-UI-006): keeps the items of the pages loaded so
 * far and the cursor of the next one. A new instance starts a new traversal, which is also how a
 * filter or sort change restarts (a cursor is bound to its filters and sort). `key` is the item's
 * identifier: an item that comes again on a later page is shown once (`mergePage`).
 */
export class PagedList<T> {
  private nextCursor: string | null = null;
  private started = false;
  private _items: readonly T[] = [];
  private _leftOut = false;

  constructor(
    private readonly fetchPage: PageFetcher<T>,
    private readonly key: ItemKey<T>,
    private readonly limit: number = DEFAULT_PAGE_LIMIT,
  ) {}

  /**
   * A traversal that has read `items` up to `nextCursor` already: a list read again in place (R-UI-213) continues from where the
   * new read stopped, so **Load more** after it neither repeats nor skips a row.
   */
  static resumed<T>(
    fetchPage: PageFetcher<T>,
    key: ItemKey<T>,
    limit: number,
    items: readonly T[],
    nextCursor: string | null,
  ): PagedList<T> {
    const list = new PagedList(fetchPage, key, limit);
    list.started = true;
    list._items = items;
    list.nextCursor = nextCursor;
    return list;
  }

  get items(): readonly T[] {
    return this._items;
  }

  /** The application does not hold the list (`Page.leftOut`). */
  get leftOut(): boolean {
    return this._leftOut;
  }

  /** True before the first load and while a next page exists. */
  get hasMore(): boolean {
    return !this.started || this.nextCursor !== null;
  }

  /**
   * Loads the next page and returns the whole list so far. A short or empty answer with a cursor is read on (R-API-010), each request
   * asking only for the rows still missing, until the page is whole, the list ends or `READ_ON_REQUESTS` requests were made; the rows
   * are added once, at the end, so a list shown from them never shows a part of the page. A row already shown is not added again
   * (`mergePage`) and does not count toward the page.
   */
  async loadMore(): Promise<readonly T[]> {
    if (!this.hasMore) return this._items;
    const items = [...this._items];
    const at = new Map(items.map((item, i) => [this.key(item), i] as const));
    let added = 0;
    let requests = 0;
    do {
      const page = await this.fetchPage(this.nextCursor, this.limit - added);
      this.started = true;
      this.nextCursor = page.nextCursor;
      this._leftOut = page.leftOut ?? false;
      added += mergePage(items, at, page.items, this.key);
      requests++;
    } while (this.nextCursor !== null && added < this.limit && requests < READ_ON_REQUESTS);
    this._items = items;
    return this._items;
  }
}
