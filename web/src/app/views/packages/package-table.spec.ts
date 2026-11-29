import { PackageSummary } from '../../api/packages-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { PagedResource } from '../../shared/paged-resource';
import { renderScreen, text } from '../../testing/screen';
import { PackageTable } from './package-table';

// The column Vulnerabilities of a list of packages (api-and-ui.md R-UI-094, the owner on 2026-11-29: "Im Allgemeinen sollen auf der
// Übersichtsseite immer die Vulnerabilities und Malware-Analyse der neusten veröffentlichten Version stehen"): the table every project's,
// and the Bastion's, list of packages is. Two rows of the fake's packages; well under a second.

async function table(items: PackageSummary[]) {
  const list = new PagedResource<PackageSummary>();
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
