import { PackageReadme } from '../../api/packages-api';
import { FormatName } from '../../shared/per-format';
import { leadsWithDocumentation } from '../repositories/leads-with-documentation';
import { readmeTabOf } from './package-version-view';

/** Every format of the enum: a new one fails the build until it is named here. */
const FORMATS: Readonly<Record<FormatName, true>> = {
  ansible: true, npm: true, nuget: true, deb: true, oci: true, generic: true, clamav: true, terraform: true, huggingface: true, ollama: true,
  pypi: true, helm: true, go: true, maven: true, apk: true, conda: true, rpm: true, cargo: true, composer: true, rubygems: true, pub: true, conan: true,
  cran: true, vsx: true, hex: true,
};

const readme: PackageReadme = { contentType: 'text/markdown', html: '<h1>acme</h1>', truncated: false, externalImagesBlocked: 0 };

describe('The README tab of a version (R-UI-218)', () => {
  it('R-UI-218 one rule for every format: a README read is content, one the server answers none for is the tab that says so or no tab', () => {
    for (const format of Object.keys(FORMATS)) {
      const leads = leadsWithDocumentation(format);
      const tab = (hasReadme: boolean, answer: PackageReadme | null | undefined, documentation = true) =>
        readmeTabOf({ format, hasReadme }, { documentation, leads, role: false, readme: answer });
      // An Ansible collection's README is the first page of its documentation, never a tab of its own.
      const offered = format === 'ansible' ? 'none' : 'empty';
      expect([format, tab(true, readme)]).toEqual([format, format === 'ansible' ? 'none' : 'content']);
      // While the README is read, and after its read failed, the tab is what the version names.
      expect([format, tab(true, undefined)]).toEqual([format, format === 'ansible' ? 'none' : 'content']);
      // A README the version names and the server answers none for is a version without one, never the tab the page opens on.
      expect([format, tab(true, null)]).toEqual([format, offered]);
      // A version that names none: the tab stands where the format leads with its documentation (Q-UI-1245), else there is none.
      expect([format, tab(false, undefined)]).toEqual([format, leads ? offered : 'none']);
      expect([format, tab(true, readme, false)]).toEqual([format, 'none']);
    }
  });

  it('R-ANS-056 a role\'s README tab is content before its README is: its note says why there is none yet', () => {
    expect(readmeTabOf({ format: 'ansible', hasReadme: false }, { documentation: true, leads: true, role: true, readme: undefined })).toBe('content');
    expect(readmeTabOf({ format: 'ansible', hasReadme: false }, { documentation: false, leads: true, role: true, readme: undefined })).toBe('none');
    expect(readmeTabOf(null, { documentation: true, leads: true, role: false, readme: undefined })).toBe('none');
  });
});
