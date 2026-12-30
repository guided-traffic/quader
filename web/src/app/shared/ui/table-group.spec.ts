import { GroupTable, LineScope, TableExtents, TableGroups, groupLines, groupStart, groupWidths, leadingCount, pairForm } from './table-group';

const table = (room: number, ...columns: [number, number][]): TableExtents => ({
  room,
  columns: columns.map(([min, max]) => ({ min, max })),
});

const member = (ids: string, extents: TableExtents, prefer = -1): GroupTable => ({ ids: ids.split(' '), extents, prefer });

describe('Table groups', () => {
  it("R-UI-277 every table of a group gets the same widths: each column's largest least and natural width, the room shared by them", () => {
    // Three tables of a role each (api, packages, worker): the node names and states differ, so each table alone would lay out other
    // columns. The natural widths fit the room: each column gains in proportion to its natural width.
    const widths = groupWidths([
      table(1000, [100, 160], [80, 120], [60, 100]),
      table(1000, [120, 200], [80, 90], [60, 60]),
      table(1000, [90, 140], [100, 180], [60, 70]),
    ]);
    // Natural widths 200, 180, 100 (480 px) in 1,000 px: 520 px more, in proportion; the px of the rounding to the widest.
    expect(widths).toEqual([417, 375, 208]);
    expect(widths!.reduce((a, b) => a + b, 0)).toBe(1000);
  });

  it('R-UI-277 where the natural widths do not fit, each column keeps its least, the one that lacks least gets it in full, the rest by what they lack', () => {
    const widths = groupWidths([table(400, [100, 400], [100, 100]), table(400, [150, 300], [50, 200])]);
    // Least 150 + 100, natural 400 + 200: 150 px to share, lacking 250 and 100; the second column's 100 first, the first gets the 50 left.
    expect(widths).toEqual([200, 200]);
    // Three columns, 130 px to share, lacking 9, 60 and 500: the 9 and the 60 in full, the 61 left to the third.
    expect(groupWidths([table(530, [100, 109], [100, 160], [200, 700])])).toEqual([109, 160, 261]);
  });

  it("R-UI-277 the column that prefers the room takes what the others leave at their natural widths, and keeps its least where they do not fit", () => {
    expect(groupWidths([table(1000, [200, 900], [100, 150], [40, 50]), table(1000, [180, 300], [100, 120], [40, 40])], 0)).toEqual([800, 150, 50]);
    // 340 px: the name keeps its least of 200, and the others stand at theirs (100 and 40).
    const tight = groupWidths([table(340, [200, 900], [100, 150], [40, 50])], 0);
    expect(tight).toEqual([200, 100, 40]);
    // A least of 157.2 px is 158, never 157: below it the browser took the fraction from the name, by another amount in each table.
    expect(groupWidths([table(400, [100, 100], [157.2, 157.2])], 0)).toEqual([242, 158]);
  });

  it("R-UI-277 a group whose columns do not fit its narrowest table's room at their least widths has no shared widths", () => {
    expect(groupWidths([table(1000, [300, 400], [300, 400]), table(500, [200, 300], [200, 300])])).toBeNull();
    expect(groupWidths([])).toBeNull();
    // Least widths that fit only by their fractions are kept exact: rounded up they needed 873 px of 872, and the table stacked.
    expect(groupWidths([table(872, [300.4, 300.4], [571.8, 571.8])])).toEqual([300.4, 571.8]);
  });

  it('R-UI-277 a group stacks together where one table does not fit; tables that cannot share in the narrowest room lay out their own', () => {
    const groups = new TableGroups();
    const got = new Map<string, [readonly number[] | null, LineScope]>();
    const tables: Record<string, object> = { narrow: {}, wide: {}, other: {} };
    const report = (name: string, t: TableExtents): void =>
      groups.report('g', tables[name]!, member('a b', t), (w, _start, scope) => got.set(name, [w, scope]));
    report('narrow', { ...table(200, [150, 150], [100, 100]), stacks: true });
    report('wide', table(1000, [300, 300], [100, 100]));
    // The narrow table does not fit: the wide one stacks with it, both without widths.
    expect(got.get('narrow')).toEqual([null, 'group']);
    expect(got.get('wide')).toEqual([null, 'group']);
    // Once it fits, they share, and the wide one is not narrowed by its room.
    report('narrow', table(1000, [150, 150], [100, 100]));
    expect(got.get('wide')).toEqual([[750, 250], 'group']);
    groups.leave('g', tables['narrow']!);
    // Two tables that fit alone but not together in the narrower one's room (400 + 120 in 500): each its own, marked so.
    report('other', table(500, [100, 100], [120, 120]));
    report('wide', table(1000, [400, 400], [100, 100]));
    expect(got.get('other')).toEqual([[227, 273], 'table']);
    expect(got.get('wide')![1]).toBe('table');
  });

  it('R-UI-277 the tables of a group stack all where one of them has to, and share again once none has to', () => {
    const groups = new TableGroups();
    const got = new Map<string, readonly number[] | null>();
    const tables: Record<string, object> = { a: {}, b: {} };
    const report = (name: string, t: TableExtents): void => groups.report('g', tables[name]!, member('a b', t), (w) => got.set(name, w));
    report('a', table(1000, [300, 300], [100, 100]));
    report('b', { ...table(300, [250, 250], [100, 100]), stacks: true });
    // b does not fit its room: a, which fits, stacks with it.
    expect(got.get('a')).toBeNull();
    expect(got.get('b')).toBeNull();
    report('b', table(1000, [250, 250], [100, 100]));
    expect(got.get('a')).toEqual([750, 250]);
    expect(got.get('b')).toEqual([750, 250]);
  });

  it('R-UI-277 the tables of a group show their pair apart where every one has the room, joined in all where one has not', () => {
    // Two tables of versions opened in a repository's rows, each with the pair (Vulnerabilities, Malware scan) and its joint column
    // (Security): apart, the joint column is hidden (0 px); joined, the two are.
    const groups = new TableGroups();
    const got = new Map<string, { widths: readonly number[] | null; joined: boolean }>();
    const tables: Record<string, object> = { a: {}, b: {} };
    const paired = (room: number, splitStacks: boolean, joinedStacks = false): GroupTable => ({
      ids: ['version', 'grade', 'malware', 'grade'],
      extents: { ...table(room, [100, 100], [150, 220], [90, 120], [0, 0]), stacks: splitStacks },
      joined: { ...table(room, [100, 100], [0, 0], [0, 0], [160, 240]), stacks: joinedStacks },
      prefer: -1,
    });
    const report = (name: string, t: GroupTable): void => groups.report('g', tables[name]!, t, (widths, _s, _c, joined) => got.set(name, { widths, joined }));
    report('a', paired(600, false));
    report('b', paired(600, false));
    // Both have the room apart: both show the two columns, the joint one keeps nothing.
    expect(got.get('a')).toEqual({ widths: [136, 301, 163, 0], joined: false });
    expect(got.get('b')).toEqual(got.get('a'));
    // b no longer has it (a narrower room): both join, with the joined form's widths.
    report('b', paired(400, true));
    expect(got.get('a')!.joined).toBe(true);
    expect(got.get('b')!.joined).toBe(true);
    expect(got.get('a')!.widths).toEqual([117, 0, 0, 283]);
    // b does not fit joined either: both stack, joined.
    report('b', paired(200, true, true));
    expect(got.get('a')).toEqual({ widths: null, joined: true });
    expect(got.get('b')).toEqual({ widths: null, joined: true });
    expect(pairForm([paired(600, false), member('version', table(600, [100, 100]))]).joined).toBe(false);
  });

  it("R-UI-277 a hidden column (a narrow column given away) keeps no room; the px of the rounding go to the widest column", () => {
    const widths = groupWidths([table(301, [100, 100], [0, 0], [100, 100])]);
    expect(widths![1]).toBe(0);
    expect(widths!.reduce((a, b) => a + b, 0)).toBe(301);
  });

  it("R-UI-277 a table in an indented section counts from the group's start: its first column is narrower by its indent", () => {
    // The repositories of a project and, 24 px further right in a section, its system repositories.
    const tables = [
      { ...table(1000, [100, 200], [100, 200]), start: 272 },
      { ...table(976, [100, 200], [100, 200]), start: 296 },
    ];
    expect(groupStart(tables)).toBe(272);
    const widths = groupWidths(tables)!;
    // The indented table's first column needs 24 px more counted from 272: least 124, natural 224. It gives its first column
    // 529 - 24 px, so its second column starts at 296 + 505 = 801, as the other's at 272 + 529.
    expect(widths).toEqual([529, 471]);
  });

  it('R-UI-277 the groups hand each table the widths on every report, and share without a table that left', () => {
    const groups = new TableGroups();
    const a: (readonly number[] | null)[] = [];
    const b: (readonly number[] | null)[] = [];
    const ta = {};
    const tb = {};
    groups.report('replicas', ta, member('name node', table(300, [100, 100], [50, 50])), (w) => a.push(w));
    groups.report('replicas', tb, member('name node', table(300, [150, 150], [50, 50])), (w) => b.push(w));
    // The second report gives both tables the widths of both.
    expect(a.at(-1)).toEqual(b.at(-1));
    expect(a.at(-1)).toEqual([225, 75]);
    // Another group is not touched; a table of the group that agrees with it on one column only shares nothing with it.
    groups.report('keys', {}, member('name node', table(300, [10, 10], [10, 10])), () => undefined);
    expect(a).toHaveLength(2);
    groups.report('replicas', {}, member('name state', table(300, [280, 280], [10, 10])), () => undefined);
    expect(a.at(-1)).toEqual([225, 75]);
    const handed = b.length;
    groups.leave('replicas', tb);
    expect(a.at(-1)).toEqual([200, 100]);
    // The table that left is handed nothing more.
    expect(b).toHaveLength(handed);
  });

  it('R-UI-277 a report that leaves the lines of the group as they are is handed back to the table that reported alone', () => {
    // Twenty tables of the same columns, as the closed sections of ten cards hold them: handing every report to every table laid each of
    // them out again, 400 times for one pass over the page.
    const groups = new TableGroups();
    let handed = 0;
    const tables = Array.from({ length: 20 }, () => ({}));
    const pass = (t: TableExtents): void => tables.forEach((o) => groups.report('g', o, member('a b', t), () => handed++));
    for (const t of [table(300, [100, 100], [50, 50]), { ...table(100, [100, 100], [50, 50]), stacks: true }]) {
      pass(t);
      handed = 0;
      pass(t);
      expect(handed).toBe(20);
    }
  });

  it('R-UI-277 tables of a group that agree on their first two or more columns share those widths and lay out the rest in what is left', () => {
    expect(leadingCount([['name', 'node', 'state', 'beat'], ['name', 'node', 'state', 'since', 'tool']])).toBe(3);
    expect(leadingCount([['a', 'b'], ['a', 'b']])).toBe(2);
    // A role's table and a scanner kind's: name, node and state shared, then a heartbeat, or a time and a tool.
    const role = member('name node state beat', table(1000, [100, 200], [50, 80], [60, 100], [70, 90]));
    const scanner = member('name node state since tool', table(1000, [120, 150], [60, 120], [60, 60], [50, 80], [40, 60]));
    const [r, s] = groupLines([role, scanner]);
    // The shared columns at their largest least and natural widths (120–200, 60–120, 60–100) beside the largest of the remaining
    // columns' (the scanner's 90–140), 560 px in 1,000: each gains in proportion, the px of the rounding to the widest.
    expect(r).toEqual({ widths: [358, 214, 178, 250], start: 0, scope: 'group' });
    // The scanner's own two columns share its 250 px in proportion to their natural widths.
    expect(s).toEqual({ widths: [358, 214, 178, 143, 107], start: 0, scope: 'group' });
    // Tables of the same columns behave as before: the same widths as `groupWidths` gives them.
    const again = groupLines([role, role, scanner]);
    expect(again[1]).toEqual(again[0]);
    expect(groupLines([role, role])[0]!.widths).toEqual(groupWidths([role.extents, role.extents]));
  });

  it("R-UI-277 a shared column that one set of a group prefers takes what every table's other columns leave, and keeps its least", () => {
    const role = (room: number): GroupTable => member('name node state beat', table(room, [100, 200], [50, 80], [60, 100], [70, 90]));
    const scanner = (room: number): GroupTable =>
      member('name node state since tool', table(room, [120, 150], [60, 120], [60, 60], [50, 80], [40, 60]), 0);
    // Room for the natural widths: the name takes 1,000 - 120 - 100 - 140 px, and every other column of both tables has its natural width
    // at least (the role's heartbeat 140 of 90, the scanner's 80 and 60).
    expect(groupLines([role(1000), scanner(1000)]).map((l) => l.widths)).toEqual([
      [640, 120, 100, 140],
      [640, 120, 100, 80, 60],
    ]);
    // 400 px: the name keeps its least (120, one px of the rounding); of the 70 px left over the others' least, the state, lacking 40,
    // gets it in full and the node and the stand-in of each set's own columns share the 30 left by what they lack; each set's own
    // columns keep their least in what is left (the role's heartbeat its natural 90 and more, the scanner's 50 and 40 px get 58 and 45).
    expect(groupLines([role(400), scanner(400)]).map((l) => l.widths)).toEqual([
      [121, 76, 100, 103],
      [121, 76, 100, 58, 45],
    ]);
  });

  it('R-UI-277 where the shared columns do not fit beside every set, each set of columns shares its own lines; below two, nothing', () => {
    // Alone each fits its 300 px; the shared columns at 150 + 100 leave 50 px, the second set's own column needs 90.
    const a = member('a b c', table(300, [150, 150], [100, 100], [50, 50]));
    const b = member('a b d', table(300, [100, 100], [100, 100], [90, 90]));
    expect(groupLines([a, a, b])).toEqual([
      { widths: [150, 100, 50], start: 0, scope: 'columns' },
      { widths: [150, 100, 50], start: 0, scope: 'columns' },
      { widths: [104, 103, 93], start: 0, scope: 'columns' },
    ]);
    // Tables that agree on their first column only are apart, as tables of other groups.
    const c = member('a e f', table(300, [100, 100], [100, 100], [90, 90]));
    expect(groupLines([a, c]).map((l) => l.scope)).toEqual(['group', 'group']);
    expect(groupLines([a, c])[1]!.widths).toEqual([104, 103, 93]);
  });
});
