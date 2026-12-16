import { vi } from 'vitest';
import { PackageSummary } from '../../api/packages-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { malwareSummary } from '../../api/testing/fakes-malware';
import { PagedResource } from '../../shared/paged-resource';
import { renderScreen, text } from '../../testing/screen';
import { PackageTable } from './package-table';

// The column Vulnerabilities of a list of packages (api-and-ui.md R-UI-094, the owner on 2026-11-29: "Im Allgemeinen sollen auf der
// Übersichtsseite immer die Vulnerabilities und Malware-Analyse der neusten veröffentlichten Version stehen"): the table every project's,
// and the Bastion's, list of packages is. Two rows of the fake's packages; well under a second.

async function table(items: PackageSummary[]) {
  const list = new PagedResource<PackageSummary>((p) => p.id);
  await list.start(async () => ({ items, nextCursor: null }));
  return renderScreen(PackageTable, { inputs: { list, project: 'web', emptyText: 'None', formatLabel: (f: string) => f } });
}

describe('The table of a list of packages (R-UI-094)', () => {
  it("R-UI-094 shows each row's newest version's grade while the rows carry grades, the dash for a row without one", async () => {
    const [a, b] = new FakePackagesApi().packages.slice(0, 2).map((p) => ({ ...p, vulnerabilityGrade: undefined }));
    const graded = await table([{ ...a!, vulnerabilityGrade: sampleGrade('B', { medium: 2 }) }, b!]);
    const headers = [...graded.root.querySelectorAll('thead th')].map((th) => text(th));
    const column = headers.findIndex((h) => h.startsWith('Vulnerabilities'));
    expect(column).toBeGreaterThan(headers.findIndex((h) => h.startsWith('Latest')));
    // Its help says what it means for every row (Q-UI-1500).
    const help = graded.root.querySelectorAll('thead th')[column]!.querySelector('quader-help');
    expect(help).not.toBeNull();
    const cells = [...graded.root.querySelectorAll('tbody tr')].map((tr) => tr.children[column]!);
    expect(cells[0]!.querySelector('quader-grade')).not.toBeNull();
    expect(text(cells[0]!)).toContain('B');
    expect(cells[1]!.querySelector('quader-no-value')).not.toBeNull();
    // A list without grades has no column (Q-UI-377): a caller or a format the installation does not scan.
    const plain = await table([a!, b!]);
    expect([...plain.root.querySelectorAll('thead th')].map((th) => text(th)).some((h) => h.startsWith('Vulnerabilities'))).toBe(false);
  });
});

describe('The column Security of a list of packages (R-UI-094, R-UI-255)', () => {
  it("R-UI-094 R-UI-255 a list whose rows carry grades and malware states has the pair apart and joined, the grade over the malware scan's word", async () => {
    const [a, b] = new FakePackagesApi().packages.slice(0, 2);
    const both = await table([
      { ...a!, vulnerabilityGrade: sampleGrade('C', { high: 2 }), malware: malwareSummary() },
      // A format without grades in a list of several (a Debian package): the dash on the grade's line, its word under it.
      { ...b!, vulnerabilityGrade: undefined, malware: malwareSummary() },
    ]);
    // The pair (Q-UI-1708): Vulnerabilities and Malware scan, and Security for both; the table shows the form that fits its room.
    const heads = [...both.root.querySelectorAll('thead th')];
    const headers = heads.map((th) => text(th));
    const column = headers.findIndex((h) => h.startsWith('Security'));
    const grades = headers.findIndex((h) => h.startsWith('Vulnerabilities'));
    const marks = headers.findIndex((h) => h.startsWith('Malware scan'));
    expect([grades, marks, column].every((i) => i > 0)).toBe(true);
    expect([grades + 1, marks + 1]).toEqual([marks, column]);
    expect(heads.map((th) => th.getAttribute('data-pair'))).toContain('joined');
    expect([heads[grades], heads[marks]].map((th) => th!.getAttribute('data-pair'))).toEqual(['split', 'split']);
    expect(heads[column]!.getAttribute('data-pair')).toBe('joined');
    // Each cell carries its form, which the stylesheet hides where the table shows the other.
    const row = both.root.querySelector('tbody tr')!;
    expect([grades, marks, column].map((i) => row.children[i]!.getAttribute('data-pair'))).toEqual(['split', 'split', 'joined']);
    expect(row.children[grades]!.querySelector('quader-grade')).not.toBeNull();
    expect(row.children[marks]!.querySelector('quader-malware-mark')).not.toBeNull();
    // Sorted on the server by the grade in both forms, as the column Vulnerabilities was (Q-UI-373), and explained for every row (Q-UI-1500).
    for (const i of [grades, column]) {
      expect(heads[i]!.querySelector('button.th-sort')).not.toBeNull();
      expect(heads[i]!.querySelector('quader-help')).not.toBeNull();
    }
    expect(heads[marks]!.querySelector('quader-help')).not.toBeNull();
    const lines = (i: number) => [...both.root.querySelectorAll('tbody tr')[i]!.children[column]!.querySelectorAll('.security-line')];
    expect(lines(0).map((l) => [!!l.querySelector('quader-grade'), !!l.querySelector('quader-malware-mark')])).toEqual([
      [true, false],
      [false, true],
    ]);
    expect(lines(1)[0]!.querySelector('quader-no-value')).not.toBeNull();
    expect(lines(1)[1]!.querySelector('quader-malware-mark')).not.toBeNull();
    // Only malware states: the list keeps the column Malware scan, no pair.
    const only = await table([{ ...a!, vulnerabilityGrade: undefined, malware: malwareSummary() }]);
    const onlyHeads = [...only.root.querySelectorAll('thead th')];
    expect(onlyHeads.map((th) => text(th)).some((h) => h.startsWith('Malware scan'))).toBe(true);
    expect(onlyHeads.map((th) => text(th)).some((h) => h.startsWith('Security'))).toBe(false);
    expect(onlyHeads.some((th) => th.hasAttribute('data-pair'))).toBe(false);
  });
});

describe('A list of packages at 1,024 px (the owner\'s "Paketliste bei 1024 px: Option e")', () => {
  it('R-UI-006 the format stands after the name and the time under the latest version; Latest is the sort by that time', async () => {
    const [a] = new FakePackagesApi().packages.slice(0, 1);
    const r = await table([a!]);
    const heads = [...r.root.querySelectorAll('thead th')];
    expect(heads.map((th) => text(th)).some((h) => h.startsWith('Format') || h.startsWith('Updated'))).toBe(false);
    const row = r.root.querySelector('tbody tr')!;
    // The format's icon and its name, in the name's line (never the icon alone, R-UI-006).
    const format = row.querySelector('th .name-line quader-format-word')!;
    expect(format.querySelector('quader-format-icon')).not.toBeNull();
    expect(text(format)).toBe(a!.format);
    // The version, and under it when it was published: relative, the absolute time its title (R-UI-103).
    const latest = row.children[1]!;
    expect(text(latest.querySelector('.latest-version')!)).toBe(a!.latestVersion);
    expect(latest.querySelector('.latest-when time')?.getAttribute('datetime')).toBe(a!.updatedAt);
    // The header Latest sorts by the time (`updatedAt`, the server's) and its help says so.
    const head = heads.find((th) => text(th).startsWith('Latest'))!;
    expect(head.querySelector('button.th-sort')).not.toBeNull();
    expect(head.querySelector('quader-help')).not.toBeNull();
    const sorted = vi.spyOn(r.fixture.componentInstance.sortChange, 'emit');
    head.querySelector<HTMLButtonElement>('button.th-sort')!.click();
    expect(sorted).toHaveBeenCalledWith({ column: 'updatedAt', direction: 'asc' });
    // The list's own cells keep 12 px each side (Q-UI-450): the class the global rule names.
    expect(r.root.querySelector('quader-data-table')!.classList.contains('package-list')).toBe(true);
  });
});
