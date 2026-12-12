import { OllamaApi } from '../../api/ollama-api';
import { FakeOllamaApi, ollamaKey, ollamaPublicKey } from '../../api/testing/fakes-ollama';
import { seriousViolations } from '../../testing/axe';
import { buttonByText, renderScreen, settle, text, typeInto } from '../../testing/screen';
import { ProfileOllamaKeys } from './profile-ollama-keys';

const fake = (get: <A>(token: abstract new (...args: never[]) => A) => A): FakeOllamaApi => get(OllamaApi) as FakeOllamaApi;
const field = (root: ParentNode, label: string): HTMLInputElement | HTMLTextAreaElement =>
  [...root.querySelectorAll<HTMLLabelElement>('label')].find((l) => text(l).startsWith(label))!.control as HTMLInputElement;

describe('Ollama keys (R-UI-284)', () => {
  it('R-UI-284 a key is named by its description; its fingerprint and its line stand only behind the checksums button', async () => {
    const { root } = await renderScreen(ProfileOllamaKeys, {
      setup: (get) => (fake(get).keyList = [ollamaKey(1), ollamaKey(2, { description: 'workstation' }), ollamaKey(3)]),
    });
    const rows = [...root.querySelectorAll('[data-testid="ollama-keys"] tbody tr')];
    expect(rows.map((tr) => text(tr.querySelector('th span')!))).toEqual(['gpu-01', 'workstation', 'gpu-03']);
    // The comment stands under a description that differs from it.
    expect(text(rows[1]!)).toContain('ollama@gpu-02');
    const table = text(root.querySelector('[data-testid="ollama-keys"]')!);
    expect(table).not.toContain('SHA256:');
    expect(table).not.toContain('AAAAC3NzaC1lZDI1NTE5');
    expect(rows[0]!.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toBe('Fingerprints of gpu-01');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-284 an empty list says so and why a key is needed', async () => {
    const { root, fixture } = await renderScreen(ProfileOllamaKeys, { setup: (get) => (fake(get).keyList = []) });
    expect(text(root)).toContain("Ollama signs in to a registry with its server's key, which a private repository and every push need.");
    root.querySelector<HTMLInputElement>('.toolbar quader-checkbox input')!.click();
    await settle(fixture);
    expect(text(root)).toContain('No Ollama keys yet.');
  });

  it("R-UI-284 the form refuses an ssh-rsa line at the field and fills the description from the key's comment", async () => {
    const { root, get, fixture } = await renderScreen(ProfileOllamaKeys, { setup: (g) => (fake(g).keyList = []) });
    buttonByText(root, 'Add Ollama key').click();
    await settle(fixture);
    typeInto(root, 'Public key', ['ssh-rsa', 'AAAAB3NzaC1yc2E' + 'Q'.repeat(40), 'me@laptop'].join(' '));
    await settle(fixture);
    buttonByText(root.querySelector('quader-token-form')!, 'Add').click();
    await settle(fixture);
    expect(text(root)).toContain('This is a key of the type ssh-rsa. Ollama signs with its ed25519 key');
    expect(fake(get).calls).toEqual([]);

    typeInto(root, 'Public key', ollamaPublicKey('K', 'ollama@gpu-07'));
    await settle(fixture);
    expect(field(root, 'Description').value).toBe('ollama@gpu-07');
    // A description the user wrote stays when another key is pasted.
    typeInto(root, 'Description', 'gpu-07 in rack 2');
    typeInto(root, 'Public key', ollamaPublicKey('L', 'ollama@gpu-08'));
    await settle(fixture);
    expect(field(root, 'Description').value).toBe('gpu-07 in rack 2');

    buttonByText(root.querySelector('quader-token-form')!, 'Add').click();
    await settle(fixture);
    expect(fake(get).lastRequest).toEqual({ publicKey: ollamaPublicKey('L', 'ollama@gpu-08'), description: 'gpu-07 in rack 2', scope: { inherit: true } });
    expect(root.querySelector('quader-token-form')).toBeNull();
    expect(text(root.querySelector('[data-testid="ollama-keys"]')!)).toContain('gpu-07 in rack 2');
  });
});
