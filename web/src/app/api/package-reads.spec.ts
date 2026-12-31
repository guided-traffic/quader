import { ImagesPart } from './packages-api';
import { EMPTY_NAMED_PAGES, namedFirst } from './package-reads';
import { Page, PagedList } from './pagination';

/** A part's pages by their cursors `0`, `1`, …; the calls are kept as `<part> <cursor> <limit>`. */
function parts(pages: Readonly<Record<ImagesPart, readonly (readonly string[])[]>>) {
  const calls: string[] = [];
  const fetcher = namedFirst<string>((part) => async (cursor, limit): Promise<Page<string>> => {
    calls.push(`${part} ${cursor} ${limit}`);
    const at = Number(cursor ?? 0);
    return { items: pages[part][at] ?? [], nextCursor: at + 1 < pages[part].length ? String(at + 1) : null };
  });
  return { calls, list: new PagedList(fetcher, (x) => x, 3) };
}

describe('The images a name names first (R-UI-052)', () => {
  it('R-UI-052 reads the pages of the named images, then those of the commit tags, each request for the rows still missing', async () => {
    const { calls, list } = parts({ named: [['main'], ['1.0']], commit: [['c1'], ['c2', 'c3']] });
    expect(await list.loadMore()).toEqual(['main', '1.0', 'c1']);
    expect(calls).toEqual(['named null 3', 'named 1 2', 'commit null 1']);
    expect(await list.loadMore()).toEqual(['main', '1.0', 'c1', 'c2', 'c3']);
    expect(list.hasMore).toBe(false);
  });

  it('R-UI-052 goes on with the commit tags after three pages without a name, and reads the rest of the named after them', async () => {
    const empty = Array.from({ length: EMPTY_NAMED_PAGES }, () => []);
    const { calls, list } = parts({ named: [...empty, [], ['main']], commit: [['c1', 'c2', 'c3'], ['c4']] });
    expect(await list.loadMore()).toEqual(['c1', 'c2', 'c3']);
    expect(calls).toEqual(['named null 3', 'named 1 3', 'named 2 3', 'commit null 3']);
    expect(await list.loadMore()).toEqual(['c1', 'c2', 'c3', 'c4', 'main']);
    expect(calls.slice(4)).toEqual(['commit 1 3', 'named 3 2', 'named 4 2']);
    expect(list.hasMore).toBe(false);
  });

  it('R-API-010 a whole page of named images that is all there is has no cursor; with a commit tag after it, it has one', async () => {
    const all = parts({ named: [['a', 'b', 'c']], commit: [] });
    await all.list.loadMore();
    expect(all.list.hasMore).toBe(false);
    const more = parts({ named: [['a', 'b', 'c']], commit: [['c1']] });
    await more.list.loadMore();
    expect(more.list.hasMore).toBe(true);
    expect(await more.list.loadMore()).toEqual(['a', 'b', 'c', 'c1']);
  });
});
