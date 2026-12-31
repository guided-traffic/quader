import { describe, expect, it } from 'vitest';
import { sampleAdvisory } from '../../api/testing/fakes-vulnerabilities';
import { expectState, openInPage } from '../../testing/states';
import { AdvisoryView } from './advisory-view';

/**
 * An advisory in a browser (R-VULN-022): one of the RustSec Advisory Database, whose record names a licence of its own (R-VULN-003), with
 * the long names a crate, its paths and its references have.
 */
const rustsec = sampleAdvisory({
  ecosystem: 'crates.io',
  id: 'RUSTSEC-2026-0142',
  aliases: ['CVE-2026-93577', 'GHSA-vr7g-88fq-vhq3'],
  kind: 'vulnerability',
  summary: 'Use after free in the buffered reader of quader-test-framed-transport',
  details: 'A reader dropped while a frame is decoded frees the buffer the decoder still reads.',
  detailsHtml: '<p>A reader dropped while a frame is decoded frees the buffer the decoder still reads.</p>',
  affected: [
    {
      name: 'quader-test-framed-transport',
      ranges: [{ type: 'SEMVER', events: [{ introduced: '0.0.0-0' }, { fixed: '0.9.14' }, { introduced: '0.10.0-rc.1' }, { fixed: '0.10.3' }] }],
      versions: [],
      fixed: ['0.9.14', '0.10.3'],
    },
  ],
  fixedVersions: ['0.9.14', '0.10.3'],
  references: [
    { type: 'ADVISORY', url: 'https://rustsec.org/advisories/RUSTSEC-2026-0142.html' },
    { type: 'REPORT', url: 'https://git.example.invalid/transport/framed-transport/-/issues/1184#note_buffered_reader_use_after_free' },
  ],
  source: { name: 'RustSec Advisory Database', license: 'CC0 1.0', url: 'https://rustsec.org/' },
});

describe('an advisory in a browser (R-VULN-022, R-VULN-003, R-UI-173, R-UI-175, R-UI-215)', () => {
  it('R-VULN-003 a RustSec advisory with the licence its record names', async () => {
    await expectState('advisory-rustsec', async () => {
      const page = (await openInPage(AdvisoryView, { advisory: rustsec })).nativeElement as HTMLElement;
      // The comma stands at the source's name.
      expect(page.querySelector('.vuln-source')!.textContent).toContain(`${rustsec.source.name}, `);
    });
  });
});
