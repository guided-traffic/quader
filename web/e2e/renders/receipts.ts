import type { Schema } from './answer';

/**
 * Quader's own signatures in the details of a version, an image and a file, for the renders of R-SIG-056's second half: npm's registry
 * signature of a local version as "Origin confirmed by registry · this installation" and the receipt attestation of every artifact. The
 * profile holds no signing identity (renders/signing.ts), so nothing in it is issued by Quader: each state is the real signatures answer
 * of the seed (renders/signatures.ts) changed in the browser by the walk (`answerWith` of screens.ts), as the section Signing identity is
 * (Q-SIG-175, Q-SIG-237). Nothing is written to the database: an issued signature names a row of `signing_identities`, which needs a key
 * sealed by the profile's key ring. The identity is the one of renders/signing.ts; its npm key ID and fingerprint are the upload's there.
 */

type Entry = Schema<'SignatureEntry'>;
type Origin = Schema<'SignatureOrigin'>;
/** A report that holds signatures and receipts: a version's repository or a file's. */
type Holder = Schema<'SignatureRepositoryReport'> | Schema<'SignatureFileReport'>;

const issuedBy: Schema<'SignatureIssuedBy'> = {
  identity: 3,
  subject: 'CN=Quader signing,O=Nordwind Logistik GmbH,C=DE',
  fingerprint: '8ab2bd4682527e32b5c568365fabc54476a3d52b3f6393468135139cad32636a',
  state: 'current',
};
const npmKeyId = 'SHA256:ppEfO0+zms4YTC+AuPEyWvx63580lKut8w80mgHwf0A';
const predicateType = 'https://github.com/guided-traffic/quader/blob/main/docs/spec/signatures.md#receipt-attestation-v1';
const later = (iso: string | undefined, seconds: number): string => new Date(Date.parse(iso ?? new Date().toISOString()) + seconds * 1000).toISOString();

/** A receipt of this installation at the item it is attached to, decoded as the API answers it (R-SIG-055). */
function receipt(id: number, repository: string, location: string, origin: Origin | null, over: Partial<Entry> = {}): Entry & { attestation: Schema<'SignatureReceipt'> } {
  const received = origin?.at ?? new Date(Date.now() - 86_400_000).toISOString();
  return {
    id,
    role: 'attestation',
    scheme: 'sigstore-bundle',
    state: 'valid',
    reason: null,
    trust: null,
    signer: issuedBy.subject,
    issuer: 'CN=Nordwind Code Signing CA 2026,OU=Corporate PKI,O=Nordwind Logistik GmbH,C=DE',
    identity: 'https://quader.nordwind-logistik.de',
    algorithm: 'ECDSA P-256',
    hashAlgorithm: 'SHA-256',
    keyIds: [],
    claimedAt: later(received, 6),
    receivedAt: later(received, 6),
    log: [],
    timestamps: [],
    predicateType,
    type: predicateType,
    subject: 'ab'.repeat(32),
    repository,
    source: 'issued',
    location,
    attachments: [{ repository, source: 'issued', location }],
    mediaType: 'application/vnd.dev.sigstore.bundle.v0.3+json',
    size: 2611,
    original: `/api/v1/signatures/objects/${'7e'.repeat(32)}`,
    issuedBy,
    attestation: {
      receivedAt: received,
      issuedAt: later(received, 6),
      // A receipt states the kind of account alone (R-SIG-051).
      origin: { upstreamUrl: null, ...(origin ?? { kind: 'uploaded', principalKind: 'user' }), principalName: null, ci: null },
      signatures: [],
      signaturesOmitted: 0,
      malware: { state: 'clean', database: 'main-62.daily-27450.bytecode-339', databaseBuiltAt: later(received, -14_400), scannedAt: later(received, 4), released: false },
      vulnerabilities: { state: 'evaluated', grade: 'B', counts: { critical: 0, high: 0, medium: 4, low: 2, unknown: 0 }, dataAt: later(received, -21_600) },
    },
    servedAs: 'api',
    ...over,
  };
}

/** The integrity states a receipt names: those of the signatures the answer lists, without their trust (R-SIG-051). */
function named(signatures: readonly Entry[]): Schema<'SignatureReceiptSignature'>[] {
  return signatures
    .filter((s) => s.role === 'publisher' || s.role === 'provenance')
    .map((s) => ({ role: s.role, scheme: s.scheme, integrity: s.state, ...(s.identity ? { identity: s.identity } : {}) }));
}

function withReceipt<H extends Holder>(r: H, made: Entry & { attestation: Schema<'SignatureReceipt'> }): H {
  made.attestation.signatures = named(r.signatures);
  return { ...r, attestations: [made, ...r.attestations] };
}

/**
 * A local npm version as an installation with an identity answers it: npmjs's registry signature replaced by Quader's own (the version
 * was published here, so the registry is this installation), the provenance as it is, and the tarball's receipt served through the API.
 */
export function issuedVersion(body: Schema<'SignatureVersionReport'>): Schema<'SignatureVersionReport'> {
  const repos = body.repositories.map((r) => {
    const published = r.origin?.at;
    const sigs = r.signatures.map((s): Entry =>
      s.role === 'registry'
        ? {
            ...s,
            // Quader checks no signature it made (R-SIG-054): no trust row; signed by the job right after the publish.
            trust: null,
            receivedAt: later(published, 1),
            signer: undefined,
            issuer: undefined,
            keyIds: [npmKeyId],
            keyId: npmKeyId,
            source: 'issued',
            attachments: s.attachments.map((a) => ({ ...a, source: 'issued' })),
            issuedBy,
          }
        : s,
    );
    const tarball = sigs.find((s) => s.path)?.path ?? '';
    return withReceipt({ ...r, signatures: sigs }, receipt(9001, r.repository, tarball, r.origin));
  });
  return { ...body, repositories: repos };
}

/** The image's receipt: a referrer beside the publisher's signatures (R-SIG-054), or through the API with the reason it gives. */
export function issuedImage(served: 'referrer' | 'hides_signature'): (body: Schema<'SignatureVersionReport'>) => Schema<'SignatureVersionReport'> {
  return (body) => ({
    ...body,
    repositories: body.repositories.map((r) => {
      const own = r.signatures.find((s) => !s.platform);
      const digest = own?.subject ?? 'ab'.repeat(32);
      const image = (own?.attachments[0]?.location ?? '').split('/_')[0] || 'portal/web';
      const over: Partial<Entry> = served === 'referrer' ? { servedAs: 'referrer' } : { servedAs: 'api', servedReason: 'hides_signature' };
      return withReceipt(r, receipt(9002, r.repository, `${image}/_manifests/sha256:${digest}`, r.origin, { subject: digest, ...over }));
    }),
  });
}

/**
 * The image signed with a Notation signature alone, whose end date, set by its signer, has passed (R-SIG-007): the anchor
 * knows the signer, and the signature reads expired.
 */
export function expiredImage(body: Schema<'SignatureVersionReport'>): Schema<'SignatureVersionReport'> {
  const repositories = body.repositories.map((r) => {
    const signatures = r.signatures
      .filter((s) => s.scheme === 'notation-jws')
      .map((s): Entry => ({ ...s, expiry: later(s.provenAt ?? s.receivedAt, 3 * 3600), trust: s.trust ? { ...s.trust, state: 'expired' } : null }));
    return { ...r, state: 'untrusted' as const, signatures, attestations: [] };
  });
  return { ...body, repositories };
}

/** A file's answer while its receipt waits for the checks (R-SIG-053): none listed yet, the details say that it follows. */
export function pendingReceiptFile(body: Schema<'SignatureFileReport'>): Schema<'SignatureFileReport'> {
  return { ...body, receiptPending: true };
}

/**
 * A generic file's answer with its receipt, which names the three signature files beside it (R-SIG-051). The profile runs no malware
 * scanner, so the file's own fact reads "Checking": its receipt is the one made at the bound of `wait_for_checks` (an hour after the
 * upload) with the malware state `pending` (R-SIG-053), "No verdict yet when it was issued".
 */
export function issuedFile(body: Schema<'SignatureFileReport'>): Schema<'SignatureFileReport'> {
  const made = receipt(9003, body.repository, body.path, body.origin, { subject: body.sha256 });
  const att = made.attestation;
  const issued = later(att.receivedAt, 3600);
  att.issuedAt = issued;
  att.malware = { state: 'pending', released: false };
  return withReceipt(body, { ...made, claimedAt: issued, receivedAt: issued });
}
