import { Page, expect } from '@playwright/test';
import type { LocalChallenge } from '../../src/app/api/login-api';
import { Schema, Schemas, amend, answerAs, problem } from './answer';
import { settle } from './settle';

/**
 * The local administrator's security keys (R-AUTH-048) on the screens that show them: the sign-in's key step, the public registration
 * page, Settings › Authentication with its declared keys, and the banner of a local administrator session. A real authenticator cannot
 * run in the renders, and the profile declares no key, so the browser's `navigator.credentials` is answered by the walk (a key that
 * waits, one the browser refuses, an assertion, a registration with a real P-256 or RSA public key made in the page) and the server's
 * answers that name keys are changed in the browser. Nothing is written. What the pictures cannot show: the browser's own dialog for
 * the key, and a sign-in the server accepts with a key. The controls are found by their markup, so the German pass walks them too.
 */

/** How the faked `navigator.credentials` answers: it waits for ever, it refuses, or it answers with a key. */
type KeyMode = 'wait' | 'refuse' | 'duplicate' | 'answer';

/**
 * Replaces `navigator.credentials.get` and `create` in every document of the page from now on. `get` answers by `window.__keyMode`;
 * `create` makes a real key pair in the page (P-256 for the first key, RSA of 2,048 bits for the second, as a Windows Hello key has),
 * so the snippet shows public keys of the lengths a person meets.
 */
async function fakeAuthenticator(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const w = window as unknown as { __keyMode?: string; __keysMade?: number };
    w.__keyMode = 'wait';
    w.__keysMade = 0;
    const bytes = (n: number, seed: number): ArrayBuffer => {
      const out = new Uint8Array(n);
      for (let i = 0; i < n; i++) out[i] = (seed * 31 + i * 7) & 0xff;
      return out.buffer;
    };
    const refuse = (name: string, message: string) => Promise.reject(new DOMException(message, name));
    const credentials = {
      get: async (): Promise<unknown> => {
        if (w.__keyMode === 'wait') return new Promise(() => undefined);
        if (w.__keyMode === 'refuse') {
          return refuse('NotAllowedError', 'The operation either timed out or was not allowed. See: https://www.w3.org/TR/webauthn-2/#sctn-privacy-considerations-client.');
        }
        return {
          rawId: bytes(64, 1),
          response: { clientDataJSON: bytes(120, 2), authenticatorData: bytes(37, 3), signature: bytes(71, 4) },
        };
      },
      create: async (): Promise<unknown> => {
        if (w.__keyMode === 'wait') return new Promise(() => undefined);
        if (w.__keyMode === 'duplicate') return refuse('InvalidStateError', 'The user attempted to register an authenticator that contains one of the credentials already registered with the relying party.');
        const rsa = (w.__keysMade ?? 0) % 2 === 1;
        const pair = (await crypto.subtle.generateKey(
          rsa
            ? { name: 'RSASSA-PKCS1-v1_5', modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: 'SHA-256' }
            : { name: 'ECDSA', namedCurve: 'P-256' },
          true,
          ['sign', 'verify'],
        )) as CryptoKeyPair;
        const spki = await crypto.subtle.exportKey('spki', pair.publicKey);
        w.__keysMade = (w.__keysMade ?? 0) + 1;
        return {
          rawId: bytes(rsa ? 16 : 64, 10 + (w.__keysMade ?? 0)),
          response: { getPublicKeyAlgorithm: () => (rsa ? -257 : -7), getPublicKey: () => spki },
        };
      },
    };
    Object.defineProperty(navigator, 'credentials', { value: credentials, configurable: true });
  });
}

async function keyMode(page: Page, mode: KeyMode): Promise<void> {
  await page.evaluate((m) => ((window as unknown as { __keyMode: string }).__keyMode = m), mode);
}

/** A GET of the app's API, of the schema `K`, answered by the server and changed in the browser. */
async function changeAnswer<K extends keyof Schemas = never>(page: Page, path: string, change: (body: Schema<NoInfer<K>>) => Schema<NoInfer<K>>): Promise<void> {
  const url = (u: URL): boolean => u.pathname === path;
  await page.unroute(url);
  await page.route(url, (route) => (route.request().method() === 'GET' ? amend<K>(route, change) : route.fallback()));
}

/** The sign-in's local form, filled, and its **Sign in** pressed. */
async function signIn(page: Page): Promise<void> {
  const form = page.locator('main form.local');
  await form.locator('input[name="username"]').fill('admin');
  await form.locator('input[type="password"]').fill('correct horse battery staple');
  await form.locator('button[type="submit"]').click();
}

/**
 * The sign-in with a declared key (`localLoginSecurityKey`): the form with its note; the browser waiting for the key; the browser's
 * refusal with its error; and the server's refusal after an assertion, which names the key as well as the password.
 */
export async function* loginKeyWalk(page: Page): AsyncGenerator<string> {
  await fakeAuthenticator(page);
  await changeAnswer<'LoginOptions'>(page, '/api/v1/auth/login-options', (body) => ({ ...body, localLogin: true, localLoginSecurityKey: true }));
  const host = new URL(page.url()).hostname;
  await page.route('**/auth/local/challenge', (route) =>
    answerAs<LocalChallenge>(route, { challenge: 'q8Xk3vQ2bN8sWm1pLr7tYc0Aq8Xk3vQ2bN8sWm1pLr7', rpId: host, timeoutMs: 120000, keys: ['Xk3vQ2bN8sWm1pLr7tYc0A'] }),
  );
  await page.route('**/auth/local/login', (route) =>
    problem(route, {
      type: '/api/v1/problems/invalid_credentials',
      title: 'Invalid credentials',
      status: 401,
      detail: 'The user name, the password or the security key is not valid.',
      code: 'invalid_credentials',
      requestId: '01JF8Q7Y3K2M9ZC4R6T1V5X8BN',
    }),
  );
  await page.reload();
  await settle(page);
  await expect(page.locator('main form.local .key-note')).toBeVisible();
  yield '';

  await keyMode(page, 'wait');
  await signIn(page);
  await expect(page.locator('main form.local quader-loading.key-waiting')).toBeVisible();
  yield 'waiting';

  // The waiting step never ends: the page is opened again for the next.
  await page.reload();
  await settle(page);
  await keyMode(page, 'refuse');
  await signIn(page);
  await expect(page.locator('main form.local quader-key-failure')).toBeVisible();
  yield 'browser-error';

  await keyMode(page, 'answer');
  await signIn(page);
  await expect(page.locator('main form.local quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The public registration page: as it opens; the browser waiting for the key; one key registered with the nudge to a second; two keys
 * (P-256 and RSA) in one snippet; and the browser's refusal of a key registered on the page already.
 */
export async function* registerKeyWalk(page: Page): AsyncGenerator<string> {
  await fakeAuthenticator(page);
  await page.reload();
  await settle(page);
  yield '';

  const register = page.locator('main form.register button[type="submit"]');
  await keyMode(page, 'wait');
  await register.click();
  await expect(page.locator('main form.register quader-loading')).toBeVisible();
  yield 'waiting';

  await page.reload();
  await settle(page);
  await keyMode(page, 'answer');
  await register.click();
  await expect(page.locator('main quader-code-window')).toBeVisible();
  await settle(page);
  yield 'one-key';

  await register.click();
  await expect(page.locator('main input[name="key-name"]')).toHaveValue('key-3');
  await settle(page);
  yield 'two-keys';

  await keyMode(page, 'duplicate');
  await register.click();
  await expect(page.locator('main form.register quader-key-failure')).toBeVisible();
  yield 'browser-error';
}

/** Two keys as the Helm configuration declares them: a hardware key and a passkey of a password manager. */
const declaredKeys: Schema<'AuthSettings'>['status']['breakGlass']['securityKeys'] = [
  { name: 'safe-a', credentialId: 'Xk3vQ2bN8sWm1pLr7tYc0AoP9sN2rL6vB4mQ8wT1yZ3uC5eG7iK0hJ2fD4sA6qW8eR0tY2uI4oP6aS8dF0gH2jK4lZ6xC8vB0nM', algorithm: 'ES256' },
  { name: 'team-passkey-vault', credentialId: 'pQ9wE2rT4yU6iO8pA0sD2f', algorithm: 'EdDSA' },
];

/**
 * Settings › Authentication with the section Status open, as the local administrator sees it: no key declared (the warning, and the
 * banner of a session opened with the password alone), two keys declared (the table, and the banner naming the key of the session),
 * and the page open at another host than the relying party ID.
 */
export async function* authSettingsKeysWalk(page: Page): AsyncGenerator<string> {
  const host = new URL(page.url()).hostname;
  const as = async (keys: typeof declaredKeys, rpId: string, sessionKey: string | null): Promise<void> => {
    await changeAnswer<'AuthSettings'>(page, '/api/v1/settings/auth', (body) => {
      const breakGlass: Schema<'AuthSettings'>['status']['breakGlass'] = { ...body.status.breakGlass, enabled: true, passwordStatus: 'ok', lockedUntil: null, rpId, securityKeys: keys };
      return { ...body, status: { ...body.status, breakGlass } };
    });
    await changeAnswer<'Whoami'>(page, '/api/v1/auth/whoami', (body) => ({
      ...body,
      principal: { ...body.principal, kind: 'break_glass', name: 'admin' },
      credential: { ...body.credential, ...(sessionKey ? { securityKey: sessionKey } : {}) },
    }));
    await page.reload();
    await settle(page);
    const status = page.locator('main quader-disclosure button[aria-expanded].toggle').last();
    if ((await status.getAttribute('aria-expanded')) === 'false') await status.click();
    await expect(status).toHaveAttribute('aria-expanded', 'true');
    await expect(page.locator('quader-banner section[data-kind="local-administrator"]')).toBeVisible();
    await settle(page);
  };
  await as([], host, null);
  yield 'no-key';
  await as(declaredKeys, host, 'safe-a');
  await expect(page.locator('main quader-data-table.security-keys')).toBeVisible();
  yield 'two-keys';
  await as(declaredKeys, 'quader.example.com', 'safe-a');
  yield 'elsewhere';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The local administrator locked after failed sign-ins (R-UI-032): the status opens by itself with the lockout's rule and **Unlock** for
 * an administrator. The lock is answered in the browser; nothing is written.
 */
export async function* authSettingsLockedWalk(page: Page): AsyncGenerator<string> {
  const until = new Date(Date.now() + 12 * 60_000).toISOString();
  await changeAnswer<'AuthSettings'>(page, '/api/v1/settings/auth', (body) => {
    const breakGlass: Schema<'AuthSettings'>['status']['breakGlass'] = { ...body.status.breakGlass, enabled: true, passwordStatus: 'ok', lockedUntil: until };
    return { ...body, status: { ...body.status, breakGlass } };
  });
  await page.reload();
  await settle(page);
  await expect(page.locator('main quader-disclosure button[aria-expanded].toggle').last()).toHaveAttribute('aria-expanded', 'true');
  await settle(page);
  yield 'locked';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
