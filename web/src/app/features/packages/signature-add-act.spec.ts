import { AnsibleApi } from '../../api/ansible-api';
import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { SessionApi } from '../../api/session-api';
import { SignaturesApi } from '../../api/signatures-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeAnsibleApi } from '../../api/testing/fakes-ansible';
import { FakePackagesApi, ansibleFixture } from '../../api/testing/fakes-packages';
import { FakeSignaturesApi, repositoryReport } from '../../api/testing/fakes-signatures';
import { describeAnsibleProblem } from '../../core/http/problem-messages-ansible';
import { button, buttonByText, expectAccessible, inProject, renderScreen, settle, text } from '../../testing/screen';
import { PackageVersionPage } from './package-version';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const SIGNATURE = '-----BEGIN PGP SIGNATURE-----\n\niHUEABYKAB0WIQQLXR86nC5Nb4obPF1+nwCitMbYDgUCaU1rAAAKCRB+nwCitMbY\n-----END PGP SIGNATURE-----\n';
type Reason = 'missing' | 'untrusted' | 'pending';

/** Gives a version's files the gate's decision of their repository: refused for `reason`, or pending. */
function gated(fake: FakePackagesApi, name: string, version: string, reason: Reason): void {
  const signatures = { state: 'none' as const, stale: false, refused: reason !== 'pending', refusedReason: reason };
  fake.versionList = fake.versionList.map((v) =>
    v.name === name && v.version === version ? { ...v, signatures, files: v.files.map((f) => ({ ...f, signatures })) } : v,
  );
}

/** The version page of `acme.tools 1.2.0`, refused in `web/ansible-local` for `reason`; `deploy` answers the check of that right. */
async function collection(reason: Reason, deploy = true) {
  const r = await renderScreen(
    PackageVersionPage,
    inProject({
      capabilities: ['content:metadata-read'],
      inputs: { format: 'ansible', name: 'acme.tools', version: '1.2.0', tab: 'files' },
      setup: (get) => {
        const fake = get(PackagesApi) as FakePackagesApi;
        ansibleFixture(fake);
        gated(fake, 'acme.tools', '1.2.0', reason);
        (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'deploy' || deploy;
      },
    }),
  );
  return { ...r, ansible: r.get(AnsibleApi) as FakeAnsibleApi, packages: r.get(PackagesApi) as FakePackagesApi, session: r.get(SessionApi) as FakeSessionApi };
}

/** Chooses the signature file in the open dialog. */
async function chooseSignature(fixture: { detectChanges(): void }, content = SIGNATURE): Promise<void> {
  const input = overlay().querySelector<HTMLInputElement>('quader-signature-add-dialog input[type="file"]')!;
  const file = new File([content], 'acme-tools-1.2.0.tar.gz.asc', { type: 'application/pgp-signature' });
  Object.defineProperty(input, 'files', { value: [file], configurable: true });
  input.dispatchEvent(new Event('change'));
  await settle(fixture as never);
}

describe('Add signature at a version its gate refuses (R-SIG-031, R-SIG-074)', () => {
  it('R-SIG-031 a deployer adds the signature file from the banner; the page reads the gate again and shows its new decision', async () => {
    const { fixture, root, ansible, packages, session } = await collection('missing');
    expect(session.checkCalls.flat()).toContainEqual({ repository: 'web/ansible-local', action: 'deploy', package: 'acme.tools' });
    button(root, 'Add signature web/ansible-local').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-signature-add-dialog')!;
    expect(text(dialog)).toContain('The signature of acme.tools 1.2.0 in web/ansible-local.');
    expect((buttonByText(dialog as HTMLElement, 'Add signature') as HTMLButtonElement).disabled).toBe(true);
    await expectAccessible(dialog as HTMLElement);
    // The signature job has not run yet: the gate's decision waits for its check (R-SIG-073).
    const real = ansible.addSignature.bind(ansible);
    ansible.addSignature = async (...args) => {
      gated(packages, 'acme.tools', '1.2.0', 'pending');
      return real(...args);
    };
    await chooseSignature(fixture);
    expect(text(dialog)).toContain('acme-tools-1.2.0.tar.gz.asc');
    buttonByText(dialog as HTMLElement, 'Add signature').click();
    await settle(fixture);
    expect(ansible.signed).toEqual([{ ref: 'web/ansible-local', collection: 'acme.tools', version: '1.2.0', signature: SIGNATURE }]);
    expect(overlay().querySelector('quader-signature-add-dialog')).toBeNull();
    expect(root.querySelector('[data-testid="signature-banner"]')).toBeNull();
  });

  it('R-SIG-031 a refused signature is the notice in the reader\'s words with the server\'s text; the file stays chosen and nothing is read again', async () => {
    const { fixture, root, ansible } = await collection('missing');
    ansible.failure = new ApiError(422, { code: 'signature_invalid', status: 422, detail: "The signature does not sign the version's MANIFEST.json." }, 'r-1');
    button(root, 'Add signature web/ansible-local').click();
    await settle(fixture);
    await chooseSignature(fixture);
    const dialog = overlay().querySelector('quader-signature-add-dialog') as HTMLElement;
    buttonByText(dialog, 'Add signature').click();
    await settle(fixture);
    const notice = text(dialog.querySelector('quader-error-notice')!);
    expect(notice).toContain(describeAnsibleProblem('signature_invalid')!);
    expect(notice).toContain("The signature does not sign the version's MANIFEST.json.");
    expect(text(dialog)).toContain('acme-tools-1.2.0.tar.gz.asc');
    expect(root.querySelector('[data-testid="signature-banner"]')).not.toBeNull();
  });

  it('R-SIG-074 a reader who may not deploy the collection there sees the banner without Add signature', async () => {
    const { root } = await collection('missing', false);
    expect(root.querySelector('[data-testid="signature-banner"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="signature-add"]')).toBeNull();
  });

  it('R-SIG-074 a version refused for another reason than a missing signature offers no Add signature', async () => {
    const { root } = await collection('untrusted');
    expect(root.querySelector('[data-testid="signature-banner"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="signature-add"]')).toBeNull();
  });

  it('R-SIG-031 through a gated virtual repository a deployer adds the signature at its gate in the tab Signatures, posted to the virtual repository', async () => {
    const r = await renderScreen(
      PackageVersionPage,
      inProject({
        capabilities: ['content:metadata-read'],
        inputs: { format: 'ansible', name: 'acme.tools', version: '1.2.0', tab: 'signatures' },
        setup: (get) => {
          const fake = get(PackagesApi) as FakePackagesApi;
          ansibleFixture(fake);
          // The local member's own gate is off: only the virtual repository's gate refuses the version, which the files do not carry.
          fake.versionList = fake.versionList.map((v) => (v.name === 'acme.tools' && v.version === '1.2.0' ? { ...v, signatures: { state: 'none', stale: false } } : v));
          (get(SignaturesApi) as FakeSignaturesApi).versionReport = {
            packageId: 'pkg_01JBQ9ANSANS',
            version: '1.2.0',
            repositories: [
              repositoryReport({
                repository: 'web/ansible',
                class: 'virtual',
                members: ['web/ansible-local'],
                state: 'none',
                signatures: [],
                gate: { onlyVerified: true, anchors: [], decision: 'refused', reason: 'missing', passedBy: null },
              }),
            ],
          };
        },
      }),
    );
    const { fixture, root } = r;
    const ansible = r.get(AnsibleApi) as FakeAnsibleApi;
    expect(root.querySelector('[data-testid="signature-banner"]')).toBeNull();
    const gate = root.querySelector('[data-testid="gate-refused"]')!;
    expect((r.get(SessionApi) as FakeSessionApi).checkCalls.flat()).toContainEqual({ repository: 'web/ansible', action: 'deploy', package: 'acme.tools' });
    button(gate, 'Add signature web/ansible').click();
    await settle(fixture);
    await chooseSignature(fixture);
    buttonByText(overlay().querySelector('quader-signature-add-dialog') as HTMLElement, 'Add signature').click();
    await settle(fixture);
    expect(ansible.signed).toEqual([{ ref: 'web/ansible', collection: 'acme.tools', version: '1.2.0', signature: SIGNATURE }]);
    expect(overlay().querySelector('quader-signature-add-dialog')).toBeNull();
  });

  it('R-SIG-074 a format whose signature is no detached one posted to the version offers no Add signature', async () => {
    const { root } = await renderScreen(
      PackageVersionPage,
      inProject({
        capabilities: ['content:metadata-read'],
        inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0', tab: 'files' },
        setup: (get) => gated(get(PackagesApi) as FakePackagesApi, '@team-a/ui', '1.4.0', 'missing'),
      }),
    );
    expect(root.querySelector('[data-testid="signature-banner"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="signature-add"]')).toBeNull();
  });
});
