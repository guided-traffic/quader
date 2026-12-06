import { provideHttpClient } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { provideFakeApis } from '../../api/testing/fakes';
import { RegisteredKey, SecurityKeys } from '../../core/security-key';
import { seriousViolations } from '../../testing/axe';
import { routes } from '../../app.routes';
import { App } from '../../app';
import { valuesSnippet } from './security-key-register';

async function open(register: (name: string) => Promise<RegisteredKey>) {
  await TestBed.configureTestingModule({
    imports: [App],
    providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), ...provideFakeApis()],
  }).compileComponents();
  const spy = vi.spyOn(TestBed.inject(SecurityKeys), 'register').mockImplementation((name) => register(name));
  const fixture = TestBed.createComponent(App);
  await TestBed.inject(Router).navigateByUrl('/login/security-key');
  await fixture.whenStable();
  const root = fixture.nativeElement as HTMLElement;
  const click = async () => {
    (root.querySelector('form.register') as HTMLFormElement).dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r, 0));
    fixture.detectChanges();
  };
  return { root, fixture, spy, click };
}

const key = (name: string, n: number): RegisteredKey => ({
  name,
  credentialId: `cred${n}`,
  publicKey: `MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE${n}`,
  algorithm: 'ES256',
});

describe('Registration of a security key', () => {
  it('R-AUTH-048 the page needs no session, names the host it registers for and proposes key-1', async () => {
    const { root } = await open(async (name) => key(name, 1));
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Register a security key');
    expect(root.querySelector('main .host code')?.textContent).toBe(location.hostname);
    expect((root.querySelector('main input[name="key-name"]') as HTMLInputElement).value).toBe('key-1');
    expect(root.querySelector('quader-code-window')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTH-048 each registered key is one more entry of the snippet, and the next name is proposed for a second key', async () => {
    let n = 0;
    const { root, spy, click } = await open(async (name) => key(name, ++n));
    await click();
    expect(root.querySelector('main [role="status"]')?.textContent).toContain('Register a second one as a spare');
    expect(root.querySelector('main form.register button')?.textContent?.trim()).toBe('Register another key');
    expect((root.querySelector('main input[name="key-name"]') as HTMLInputElement).value).toBe('key-2');
    await click();
    expect(spy.mock.calls.map((c) => c[0])).toEqual(['key-1', 'key-2']);
    // The second registration keeps the first key out, so one key is not declared twice.
    expect(spy.mock.calls[1]?.[2]).toEqual(['cred1']);
    expect(root.querySelector('main [role="status"]')?.textContent?.trim()).toBe('2 keys registered.');
    expect(valuesSnippet([key('key-1', 1), key('key-2', 2)])).toBe(
      'config:\n  auth:\n    break_glass:\n      security_keys:\n' +
        '        - name: key-1\n          credential_id: cred1\n          public_key: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE1\n' +
        '        - name: key-2\n          credential_id: cred2\n          public_key: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE2\n',
    );
  });

  it('R-AUTH-048 a name outside the configuration\'s rule or taken on the page registers nothing', async () => {
    const { root, fixture, spy, click } = await open(async (name) => key(name, 1));
    const input = root.querySelector('main input[name="key-name"]') as HTMLInputElement;
    input.value = 'Safe A';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    await click();
    expect(spy).not.toHaveBeenCalled();
    expect(root.querySelector('main .field-error')?.textContent).toContain('single hyphens');
  });

  it('R-AUTH-048 R-UI-216 a failed registration shows the browser\'s error by name and message', async () => {
    const { root, click } = await open(async () => {
      throw new DOMException('The authenticator was previously registered.', 'InvalidStateError');
    });
    await click();
    const notice = root.querySelector('main quader-key-failure');
    expect(notice?.querySelector('[role="alert"]')?.textContent).toContain('was registered on this page already');
    expect(notice?.textContent).toContain('InvalidStateError');
    expect(notice?.textContent).toContain('The authenticator was previously registered.');
  });
});
