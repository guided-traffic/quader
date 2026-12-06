import { TestBed } from '@angular/core/testing';
import { SecurityKeyError, SecurityKeys, base64, base64url, fromBase64url } from './security-key';

/** A browser with WebAuthn whose `navigator.credentials` the test answers; undone after each test. */
function withCredentials(credentials: Partial<CredentialsContainer>): void {
  vi.stubGlobal('PublicKeyCredential', vi.fn());
  Object.defineProperty(navigator, 'credentials', { value: credentials, configurable: true });
}

const bytes = (...b: number[]) => new Uint8Array(b).buffer;

describe('SecurityKeys', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, 'credentials');
  });

  it('R-AUTH-048 the configuration\'s encodings: base64url without padding for an ID, standard base64 for a public key', () => {
    expect(base64url(bytes(0xfb, 0xff, 0xfe))).toBe('-__-');
    expect(base64(bytes(0xfb, 0xff, 0xfe, 0x01))).toBe('+//+AQ==');
    expect([...fromBase64url('-__-')]).toEqual([0xfb, 0xff, 0xfe]);
    expect([...fromBase64url('AQ')]).toEqual([1]);
  });

  it('R-AUTH-048 a registration asks for the three accepted algorithms, no attestation, the page\'s host, and keeps the keys of the visit out', async () => {
    const create = vi.fn(async () => ({
      rawId: bytes(1, 2, 3),
      response: { getPublicKeyAlgorithm: () => -7, getPublicKey: () => bytes(0x30, 0x59) },
    }));
    withCredentials({ create: create as unknown as CredentialsContainer['create'] });
    const key = await TestBed.inject(SecurityKeys).register('key-2', 'quader.example.com', ['AQID']);
    expect(key).toEqual({ name: 'key-2', credentialId: 'AQID', publicKey: 'MFk=', algorithm: 'ES256' });
    const options = (create.mock.calls[0] as unknown as [CredentialCreationOptions])[0].publicKey!;
    expect(options.rp).toEqual({ id: 'quader.example.com', name: 'Quader' });
    expect(options.attestation).toBe('none');
    expect(options.pubKeyCredParams.map((p) => p.alg)).toEqual([-7, -8, -257]);
    expect(options.user.name).toBe('Local administrator · key-2');
    expect([...new Uint8Array(options.excludeCredentials![0]!.id as ArrayBuffer)]).toEqual([1, 2, 3]);
  });

  it('R-AUTH-048 a browser that does not hand out the public key is a failure of its own, not an entry without a key', async () => {
    withCredentials({
      create: (async () => ({ rawId: bytes(1), response: { getPublicKeyAlgorithm: () => -8, getPublicKey: () => null } })) as unknown as CredentialsContainer['create'],
    });
    await expect(TestBed.inject(SecurityKeys).register('key-1', 'localhost', [])).rejects.toMatchObject({ reason: 'no-public-key' });
  });

  it('R-AUTH-048 a sign-in asks the declared credentials for the challenge and returns every part in base64url', async () => {
    const get = vi.fn(async () => ({
      rawId: bytes(1, 2, 3),
      response: { clientDataJSON: bytes(0x7b, 0x7d), authenticatorData: bytes(0), signature: bytes(0xff) },
    }));
    withCredentials({ get: get as unknown as CredentialsContainer['get'] });
    const out = await TestBed.inject(SecurityKeys).assert({ challenge: 'AAEC', rpId: 'quader.example.com', timeoutMs: 120000, keys: ['AQID'] });
    expect(out).toEqual({ credentialId: 'AQID', clientDataJSON: 'e30', authenticatorData: 'AA', signature: '_w' });
    const options = (get.mock.calls[0] as unknown as [CredentialRequestOptions])[0].publicKey!;
    expect(options.rpId).toBe('quader.example.com');
    expect(options.userVerification).toBe('preferred');
    expect([...new Uint8Array(options.challenge as ArrayBuffer)]).toEqual([0, 1, 2]);
  });

  it('R-AUTH-048 without WebAuthn the step fails with its own reason before it asks the browser', async () => {
    await expect(TestBed.inject(SecurityKeys).assert({ challenge: 'AA', rpId: 'x', timeoutMs: 1, keys: [] })).rejects.toBeInstanceOf(
      SecurityKeyError,
    );
  });
});
