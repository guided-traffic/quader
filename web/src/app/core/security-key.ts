import { Injectable } from '@angular/core';
import { LocalChallenge, SecurityKeyAssertion } from '../api/login-api';

/** The signature algorithms the local administrator's keys may use (R-AUTH-048), by their COSE numbers. */
const ALGORITHMS: ReadonlyMap<number, RegisteredKey['algorithm']> = new Map([
  [-7, 'ES256'],
  [-8, 'EdDSA'],
  [-257, 'RS256'],
]);

/** How long the browser waits for a key while a key is registered: the sign-in's challenge lives as long (R-AUTH-048). */
const REGISTER_TIMEOUT_MS = 120_000;

/** A key registered on the page `/login/security-key`: the entry of `config.auth.break_glass.security_keys` (R-AUTH-048). */
export interface RegisteredKey {
  readonly name: string;
  /** The credential ID, base64url without padding, as the configuration reads it. */
  readonly credentialId: string;
  /** The key's SubjectPublicKeyInfo in base64, as the configuration reads it. */
  readonly publicKey: string;
  readonly algorithm: 'ES256' | 'EdDSA' | 'RS256';
}

/**
 * A failure of the security-key step that is not the browser's own `DOMException`: the browser offers no WebAuthn at all
 * (`unavailable`), or it registered a key whose public key it does not hand out (`no-public-key`, `getPublicKey()` answered null for
 * a key type it cannot encode) or whose algorithm Quader does not accept (`algorithm`).
 */
export class SecurityKeyError extends Error {
  constructor(
    readonly reason: 'unavailable' | 'no-public-key' | 'algorithm',
    message: string,
  ) {
    super(message);
    this.name = 'SecurityKeyError';
  }
}

/** Bytes as base64url without padding: a credential ID and the parts of an assertion (R-AUTH-048). */
export function base64url(bytes: ArrayBuffer | ArrayBufferView): string {
  return base64(bytes).replace(/\+/g, '-').replace(/\//g, '_').replace(/(?<!=)=+$/, '');
}

/** Bytes as standard base64 with padding: the public key's SubjectPublicKeyInfo of the configuration. */
export function base64(bytes: ArrayBuffer | ArrayBufferView): string {
  const view = bytes instanceof ArrayBuffer ? new Uint8Array(bytes) : new Uint8Array(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let text = '';
  for (const b of view) text += String.fromCharCode(b);
  return btoa(text);
}

/** base64url (with or without padding) as bytes. */
export function fromBase64url(text: string): Uint8Array<ArrayBuffer> {
  const plain = text.replace(/-/g, '+').replace(/_/g, '/');
  const bin = atob(plain + '='.repeat((4 - (plain.length % 4)) % 4));
  const out = new Uint8Array(new ArrayBuffer(bin.length));
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function random(size: number): Uint8Array<ArrayBuffer> {
  return crypto.getRandomValues(new Uint8Array(new ArrayBuffer(size)));
}

/**
 * The browser's security-key step of the local administrator (R-AUTH-048), the one place that calls `navigator.credentials`: the
 * assertion of a sign-in, and the registration of a key whose public key becomes an entry of the Helm configuration. A failure is the
 * browser's `DOMException` as it was thrown (its name and message are shown with the problem, R-UI-216) or a `SecurityKeyError`.
 * Every modern browser Quader supports hands out the public key (`getPublicKey()`: Chromium 85, Firefox 119, Safari 16), so no
 * attestation is parsed here or on the server.
 */
@Injectable({ providedIn: 'root' })
export class SecurityKeys {
  /** Whether this browser offers the step: a secure context with WebAuthn. */
  available(): boolean {
    return typeof window !== 'undefined' && typeof window.PublicKeyCredential === 'function' && !!navigator.credentials;
  }

  /** Asks a declared key to sign the challenge (`navigator.credentials.get`), user verification preferred, not required. */
  async assert(challenge: LocalChallenge): Promise<SecurityKeyAssertion> {
    this.requireAvailable();
    const credential = (await navigator.credentials.get({
      publicKey: {
        challenge: fromBase64url(challenge.challenge),
        rpId: challenge.rpId,
        allowCredentials: challenge.keys.map((id) => ({ type: 'public-key' as const, id: fromBase64url(id) })),
        userVerification: 'preferred',
        timeout: challenge.timeoutMs,
      },
    })) as PublicKeyCredential | null;
    if (!credential) throw new DOMException('The browser returned no credential.', 'NotAllowedError');
    const response = credential.response as AuthenticatorAssertionResponse;
    return {
      credentialId: base64url(credential.rawId),
      clientDataJSON: base64url(response.clientDataJSON),
      authenticatorData: base64url(response.authenticatorData),
      signature: base64url(response.signature),
    };
  }

  /**
   * Registers a new key for `rpId` (`navigator.credentials.create`, attestation `none`): nothing reaches the server. `exclude` are
   * the credential IDs registered before in this visit, so the same key is not registered twice. A fresh user handle per key keeps
   * two passkeys of one password manager apart.
   */
  async register(name: string, rpId: string, exclude: readonly string[]): Promise<RegisteredKey> {
    this.requireAvailable();
    const label = $localize`:@@security-key.account:Local administrator · ${name}:name:`;
    const credential = (await navigator.credentials.create({
      publicKey: {
        rp: { id: rpId, name: 'Quader' },
        user: { id: random(16), name: label, displayName: label },
        challenge: random(32),
        pubKeyCredParams: [...ALGORITHMS.keys()].map((alg) => ({ type: 'public-key' as const, alg })),
        authenticatorSelection: { residentKey: 'preferred', userVerification: 'preferred' },
        attestation: 'none',
        excludeCredentials: exclude.map((id) => ({ type: 'public-key' as const, id: fromBase64url(id) })),
        timeout: REGISTER_TIMEOUT_MS,
      },
    })) as PublicKeyCredential | null;
    if (!credential) throw new DOMException('The browser returned no credential.', 'NotAllowedError');
    const response = credential.response as AuthenticatorAttestationResponse;
    const algorithm = ALGORITHMS.get(response.getPublicKeyAlgorithm());
    if (!algorithm) {
      throw new SecurityKeyError('algorithm', `The key signs with the COSE algorithm ${response.getPublicKeyAlgorithm()}.`);
    }
    const spki = response.getPublicKey();
    if (!spki) throw new SecurityKeyError('no-public-key', `getPublicKey() returned null for ${algorithm}.`);
    return { name, credentialId: base64url(credential.rawId), publicKey: base64(spki), algorithm };
  }

  private requireAvailable(): void {
    if (!this.available()) {
      throw new SecurityKeyError('unavailable', 'window.PublicKeyCredential is not defined: no WebAuthn in this browser or context.');
    }
  }
}
