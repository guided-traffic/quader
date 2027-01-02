import { SignatureReads } from '../../api/signature-reads';
import { SignatureGatePlatform, SignatureGateView, SignatureRelease, SignaturesApi } from '../../api/signatures-api';
import { FakeSignaturesApi, signatureRelease } from '../../api/testing/fakes-signatures';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { SignatureGate } from './signature-gate';

const AMD = `sha256:${'a1'.repeat(32)}`;
const ARM = `sha256:${'b2'.repeat(32)}`;
const S390X = `sha256:${'c3'.repeat(32)}`;

/** A gate that refuses the index of portal/api 1.4.0 as unsigned, with the platforms the answer decides apart. */
function refusedIndex(platforms: SignatureGatePlatform[]): SignatureGateView {
  return { onlyVerified: true, anchors: [], decision: 'refused', reason: 'missing', passedBy: null, platforms };
}

const platform = (p: string, digest: string, over: Partial<SignatureGatePlatform> = {}): SignatureGatePlatform => ({
  platform: p,
  digest,
  decision: 'pass',
  reason: null,
  passedBy: { kind: 'signature', signature: 41 },
  ...over,
});

async function gate(view: SignatureGateView, setup?: (api: FakeSignaturesApi) => void, platformTotal = 0) {
  const r = await renderScreen(SignatureGate, {
    setup: (get) => setup?.(get(SignaturesApi) as FakeSignaturesApi),
    providers: [{ provide: SignatureReads, useExisting: SignaturesApi }],
    inputs: {
      gate: view,
      repository: 'portal/docker-local',
      artifacts: [{ name: 'portal/api 1.4.0', sha256: 'd'.repeat(64), refusedReason: 'missing' }],
      platforms: view.platforms?.map((p) => p.platform) ?? [],
      platformTotal,
    },
  });
  await settle(r.fixture);
  return r;
}

/** Each listed platform by its words, without the glyph names of its icons. */
function rows(root: HTMLElement): string[] {
  return [...root.querySelectorAll('[data-testid="gate-platform"]')].map((li) => {
    const copy = li.cloneNode(true) as Element;
    copy.querySelectorAll('.material-icons').forEach((i) => i.remove());
    return text(copy);
  });
}

describe('A refused image index names each platform\'s decision (R-SIG-074, R-SIG-063)', () => {
  it('R-SIG-074 two platforms, one passing on its own signature and one refused: each with its decision, the passing one with its digest to pull behind its checksums button, and why it is still served; passes axe', async () => {
    const { root } = await gate(
      refusedIndex([platform('linux/amd64', AMD), platform('linux/arm64', ARM, { decision: 'refused', reason: 'untrusted', passedBy: null })]),
    );
    const block = root.querySelector('[data-testid="gate-platform-decisions"]')!;
    expect(text(block.querySelector('.gate-platforms-head')!)).toBe(
      '1 of 2 platforms passes. A platform that passes is still served when a client pulls it by its digest.',
    );
    expect(rows(root)).toEqual([
      'linux/amd64 Passes A signature this repository accepts verifies it.',
      'linux/arm64 Refused here No trust anchor this repository accepts knows the signer of its publisher\'s or its build\'s signature, or the signature is past the end date its signer set.',
    ]);
    // The digest is a detail (R-UI-283): not in the row's words, behind the platform's checksums button.
    expect(block.querySelector('[data-decision="pass"] quader-hash-details button')?.getAttribute('aria-label')).toBe('Checksums of linux/amd64');
    expect(block.querySelector('[data-decision="refused"] quader-hash-details')).toBeNull();
    // The index itself stays refused, and no platform reads as signed through it.
    expect(root.querySelector('[data-testid="gate-refused"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="gate-platforms"]')).toBeNull();
    await expectAccessible(root);
  });

  it('R-SIG-074 three platforms with one not checked and one never fetched: a release passes the first, the others say why nothing is decided', async () => {
    const { root } = await gate(
      refusedIndex([
        platform('linux/amd64', AMD, { passedBy: { kind: 'release', signature: null } }),
        platform('linux/arm64', ARM, { decision: 'pending', passedBy: null }),
        platform('linux/s390x', S390X, { decision: 'not_stored', passedBy: null }),
      ]),
    );
    expect(text(root.querySelector('.gate-platforms-head')!)).toBe(
      '1 of 3 platforms passes. A platform that passes is still served when a client pulls it by its digest.',
    );
    expect(rows(root)).toEqual([
      'linux/amd64 Passes Released for this repository',
      'linux/arm64 Not checked yet',
      'linux/s390x Not fetched yet: decided when a client pulls it.',
    ]);
  });

  it('R-SIG-073 a gate of any anchor says so; a reader who is not told the accepted anchors gets no line of them, and the decision with its reason as everyone', async () => {
    const line = (r: HTMLElement) => r.querySelector('.gate-anchors');
    const refused = refusedIndex([]);
    const { root: any } = await gate(refused);
    expect(text(line(any)!)).toBe('Accepted trust anchors: Any trust anchor of this repository');
    const { root: reader } = await gate({ ...refused, anchors: null });
    expect(line(reader)).toBeNull();
    expect(text(reader)).not.toContain('trust anchors:');
    expect(text(reader.querySelector('[data-testid="gate-refused"]')!)).toBe(text(any.querySelector('[data-testid="gate-refused"]')!));
    await expectAccessible(reader);
  });

  it('R-SIG-070 a released artifact shows who released it and why; a reader both are withheld from reads "by someone" and no line for the reason', async () => {
    const released = async (release: Partial<SignatureRelease>): Promise<string> => {
      const view: SignatureGateView = { onlyVerified: true, anchors: [], decision: 'pass', reason: null, passedBy: { kind: 'release', signature: null } };
      const { root } = await gate(view, (api) => (api.releaseList = { 'portal/docker-local': [signatureRelease({ sha256: 'd'.repeat(64), ...release })] }));
      return text(root.querySelector('[data-testid="gate-released"]')!);
    };
    const told = await released({ reason: 'Needed for the hotfix.' });
    expect(told).toContain('by noor');
    expect(told).toContain('Reason: Needed for the hotfix.');
    const withheld = await released({ reason: null, releasedBy: null });
    expect(withheld).toContain('by someone');
    expect(withheld).not.toContain('Reason');
  });

  it('R-SIG-074 no platform passes: the count alone, without the sentence about digests', async () => {
    const { root } = await gate(refusedIndex([platform('linux/amd64', AMD, { decision: 'refused', reason: 'missing', passedBy: null })]));
    expect(text(root.querySelector('.gate-platforms-head')!)).toBe('0 of 1 platform pass.');
  });

  it('R-UI-215 an index of many platforms lists ten and grows the page with the rest on request', async () => {
    const many = Array.from({ length: 14 }, (_, i) =>
      platform(`linux/arch${i}`, `sha256:${i.toString(16).padStart(64, '0')}`, { decision: 'refused', reason: 'missing', passedBy: null }),
    );
    const { root, fixture } = await gate(refusedIndex(many));
    expect(rows(root)).toHaveLength(10);
    const all = root.querySelector<HTMLButtonElement>('[data-testid="gate-platforms-all"]')!;
    expect(text(all)).toBe('Show all 14 platforms');
    all.click();
    await settle(fixture);
    expect(rows(root)).toHaveLength(14);
    expect(root.querySelector('[data-testid="gate-platforms-all"]')).toBeNull();
    expect(root.querySelector('[data-testid="gate-platforms-listed"]')).toBeNull();
  });

  it('R-SIG-074 an index of more platforms than the server lists says how many the answers cover', async () => {
    const one = refusedIndex([platform('linux/amd64', AMD, { decision: 'refused', reason: 'missing', passedBy: null })]);
    const { root } = await gate(one, undefined, 1240);
    expect(text(root.querySelector('[data-testid="gate-platforms-listed"]')!)).toBe("This covers the first 1 of the image's 1,240 platforms.");
  });

  it('R-SIG-063 an index that passes on its own signature keeps saying each platform is signed through it, and lists no decisions', async () => {
    const { root } = await gate({
      onlyVerified: true,
      anchors: [],
      decision: 'pass',
      reason: null,
      passedBy: { kind: 'signature', signature: 7 },
      platforms: [platform('linux/amd64', AMD, { passedBy: { kind: 'signature', signature: 7 } })],
    });
    expect(root.querySelector('[data-testid="gate-platform-decisions"]')).toBeNull();
  });
});
