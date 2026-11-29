import { TableExtents, TableGroups, groupStart, groupWidths } from './table-group';

const table = (room: number, ...columns: [number, number][]): TableExtents => ({
  room,
  columns: columns.map(([min, max]) => ({ min, max })),
});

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

  it('R-UI-277 where the natural widths do not fit, each column keeps its least and the rest goes by what it lacks', () => {
    const widths = groupWidths([table(400, [100, 400], [100, 100]), table(400, [150, 300], [50, 200])]);
    // Least 150 + 100, natural 400 + 200: 150 px to share, lacking 250 and 100.
    expect(widths).toEqual([258, 142]);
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

  it('R-UI-277 a table stacks by its own columns and shares nothing; tables that cannot share in the narrowest room lay out their own', () => {
    const groups = new TableGroups();
    const got = new Map<string, [readonly number[] | null, boolean]>();
    const tables: Record<string, object> = { narrow: {}, wide: {}, other: {} };
    const report = (name: string, t: TableExtents): void =>
      groups.report('g\na b', tables[name]!, t, -1, (w, _start, own) => got.set(name, [w, own]));
    report('narrow', { ...table(200, [150, 150], [100, 100]), stacks: true });
    report('wide', table(1000, [300, 300], [100, 100]));
    // The table that stacks takes no widths, and the one that fits is not narrowed by its room.
    expect(got.get('narrow')).toEqual([null, false]);
    expect(got.get('wide')).toEqual([[750, 250], false]);
    // Two tables that fit alone but not together in the narrower one's room (400 + 120 in 500): each its own, marked so.
    report('other', table(500, [100, 100], [120, 120]));
    report('wide', table(1000, [400, 400], [100, 100]));
    expect(got.get('other')).toEqual([[227, 273], true]);
    expect(got.get('wide')![1]).toBe(true);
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
    groups.report('replicas\nname node', ta, table(300, [100, 100], [50, 50]), -1, (w) => a.push(w));
    groups.report('replicas\nname node', tb, table(300, [150, 150], [50, 50]), -1, (w) => b.push(w));
    // The second report gives both tables the widths of both.
    expect(a.at(-1)).toEqual(b.at(-1));
    expect(a.at(-1)).toEqual([225, 75]);
    // Another group (other columns) is not touched.
    groups.report('replicas\nname state', {}, table(300, [10, 10], [10, 10]), -1, () => undefined);
    expect(a).toHaveLength(2);
    groups.leave('replicas\nname node', tb);
    expect(a.at(-1)).toEqual([200, 100]);
    expect(b).toHaveLength(1);
  });
});
