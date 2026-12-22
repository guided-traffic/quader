import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { KeyRotation, SigningKey, SigningKeyCreate, SigningKeyList, SigningKeysApi } from '../signing-keys-api';

/*
 * The in-memory fake of the signing keys of a repository (R-UI-047 component tier). It follows the state rules of R-REPO-080: one
 * primary, at most one next key, a primary cannot be retired directly, a withheld key is confirmed or reinstated. It holds no private
 * key; a created key gets a made-up fingerprint and certificate.
 */

export function signingKey(fingerprint: string, state: SigningKey['state'], over: Partial<SigningKey> = {}): SigningKey {
  return {
    kind: 'openpgp',
    fingerprint,
    keyName: null,
    keyId: null,
    sshFingerprint: null,
    algorithm: 22,
    bits: 256,
    keyCreatedAt: '2026-11-01T08:00:00Z',
    boundSince: '2026-11-01T08:00:00Z',
    state,
    origin: 'generated',
    publicKey: `-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nfake-${fingerprint}\n-----END PGP PUBLIC KEY BLOCK-----\n`,
    createdAt: '2026-11-01T09:00:00Z',
    createdBy: 'user:ops',
    promotedAt: '2026-11-01T09:00:00Z',
    promotedBy: 'user:ops',
    withheldAt: null,
    retiredAt: null,
    retiredBy: null,
    ...over,
  };
}

export const PRIMARY_KEY = signingKey('3F2A0000000000000000000000000000000090C0', 'primary');

function problem(status: number, code: string, detail: string): ApiError {
  return new ApiError(status, { code, detail }, null);
}

@Injectable()
export class FakeSigningKeysApi extends SigningKeysApi {
  keys: SigningKey[] = [PRIMARY_KEY];
  rotation: KeyRotation = 'co-sign';
  kind: SigningKeyList['kind'] = 'openpgp';
  /** The refusal the next call of any operation throws once (for the failure paths). */
  failure: ApiError | null = null;
  calls: string[] = [];
  private serial = 0;

  private enter(call: string): void {
    this.calls.push(call);
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  private find(fingerprint: string): SigningKey {
    const k = this.keys.find((x) => x.fingerprint === fingerprint);
    if (!k) throw problem(404, 'not_found', 'no such key');
    return k;
  }

  private put(k: SigningKey): void {
    this.keys = this.keys.map((x) => (x.fingerprint === k.fingerprint ? k : x));
  }

  private has(state: SigningKey['state']): boolean {
    return this.keys.some((k) => k.state === state);
  }

  private listing(): SigningKeyList {
    return { kind: this.kind, rotation: this.rotation, keys: [...this.keys].reverse() };
  }

  override async list(): Promise<SigningKeyList> {
    this.enter('list');
    return this.listing();
  }

  override async createNext(_ref: string, body: SigningKeyCreate): Promise<SigningKey> {
    this.enter(body.generate ? 'create:generate' : 'create:import');
    if (this.has('next')) throw problem(409, 'signing_key_state', 'a next key exists');
    if (!body.generate && !body.privateKey) throw problem(422, 'signing_key_unsupported', 'no key given');
    const n = String(++this.serial).padStart(4, '0');
    const key = signingKey(`A1B2${n}000000000000000000000000000000FF`.slice(0, 40), 'next', {
      origin: body.generate ? 'generated' : 'imported',
      createdAt: '2026-11-09T09:00:00Z',
      promotedAt: null,
      promotedBy: null,
    });
    this.keys = [...this.keys, key];
    return key;
  }

  override async promote(): Promise<SigningKeyList> {
    this.enter('promote');
    const next = this.keys.find((k) => k.state === 'next');
    if (!next) throw problem(409, 'signing_key_state', 'there is no next key');
    this.keys = this.keys.map((k) =>
      k.state === 'primary'
        ? { ...k, state: 'retired', retiredAt: '2026-11-09T10:00:00Z' }
        : k.fingerprint === next.fingerprint
          ? { ...k, state: 'primary', promotedAt: '2026-11-09T10:00:00Z' }
          : k,
    );
    return this.listing();
  }

  override async retire(_ref: string, fingerprint: string): Promise<void> {
    this.enter(`retire:${fingerprint}`);
    const k = this.find(fingerprint);
    if (k.state !== 'next' && k.state !== 'withheld') throw problem(409, 'signing_key_state', 'the key cannot be retired');
    this.put({ ...k, state: 'retired', retiredAt: '2026-11-09T10:00:00Z' });
  }

  override async reinstate(_ref: string, fingerprint: string): Promise<SigningKey> {
    this.enter(`reinstate:${fingerprint}`);
    const k = this.find(fingerprint);
    if (k.state !== 'withheld') throw problem(409, 'signing_key_state', 'the key is not withheld');
    const state = !this.has('primary') ? 'primary' : !this.has('next') ? 'next' : null;
    if (!state) throw problem(409, 'signing_key_state', 'the repository has a primary and a next key');
    const back: SigningKey = { ...k, state, withheldAt: null };
    this.put(back);
    return back;
  }
}

export function provideSigningKeysFakes(): Provider[] {
  return [{ provide: SigningKeysApi, useClass: FakeSigningKeysApi }];
}
