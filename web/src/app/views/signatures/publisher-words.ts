import { SignatureEntry } from '../../api/signatures-api';
import { safeHttpUrl } from '../../features/packages/package-links';

/*
 * What the details say of a publisher statement (signatures.md R-SIG-083, Q-SIG-456, Q-SIG-463): the statement a signature was held to
 * in a person's words under **Published from**, with a link to the repository where it names one, and the sentence of its verdict. The
 * certificate's identity, its issuer and the statement's members stay in the technical details (R-UI-283). A signature without a
 * statement keeps the sentences of R-SIG-035.
 */

/** The statement as **Published from** shows it: its words, the repository's address where it names one, its members for the details. */
export interface PublishedFrom {
  readonly kind: string;
  readonly words: string;
  readonly href: string | null;
  /** Every member of the statement but its kind, `name: value`, as the format keeps it: the technical details' lines. */
  readonly lines: readonly string[];
}

const GITHUB_ISSUER = 'https://token.actions.githubusercontent.com';
const GITLAB_ISSUER = 'https://gitlab.com';

/** The statement of an entry in words, or null for an entry without one. */
export function publishedFrom(e: Pick<SignatureEntry, 'publisher'>): PublishedFrom | null {
  const p = e.publisher;
  if (!p || typeof p !== 'object') return null;
  const kind = text(p['kind']);
  const lines = Object.entries(p)
    .filter(([k, v]) => k !== 'kind' && v !== null && v !== undefined && v !== '' && !(typeof v === 'object' && Object.keys(v).length === 0))
    .map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`);
  const repository = text(p['repository']);
  switch (kind) {
    case 'GitHub': {
      // GitHub Enterprise Cloud's issuer is github.com's with the enterprise's slug as its path; another issuer names its own host.
      const issuer = claimsIssuer(p) ?? GITHUB_ISSUER;
      const host = issuer === GITHUB_ISSUER || issuer.startsWith(`${GITHUB_ISSUER}/`) ? 'github.com' : hostOf(issuer);
      const repo = host === 'github.com' ? repository : `${host}/${repository}`;
      const workflow = text(p['workflow']);
      return { kind, words: $localize`:@@sig.publisher.github:GitHub · ${repo}:repository: · workflow ${workflow}:workflow:`, href: forge(host, repository), lines };
    }
    case 'GitLab': {
      const host = hostOf(claimsIssuer(p) ?? GITLAB_ISSUER);
      const repo = host === 'gitlab.com' ? repository : `${host}/${repository}`;
      return { kind, words: `GitLab · ${repo} · ${text(p['workflow_filepath'])}`, href: forge(host, repository), lines };
    }
    case 'Google':
      return { kind, words: `Google · ${text(p['email'])}`, href: null, lines };
    case 'CircleCI': {
      const origin = vcsOrigin(text(p['vcs_origin']));
      return { kind, words: origin ? `CircleCI · ${origin.path}` : 'CircleCI', href: origin?.href ?? null, lines };
    }
    case 'npm': {
      const href = safeHttpUrl(repository);
      return { kind, words: href ? repositoryWords(href) : $localize`:@@sig.publisher.npm-none:No repository named`, href, lines };
    }
    default:
      return { kind, words: kind || $localize`:@@sig.publisher.unnamed:A publisher of no kind`, href: null, lines };
  }
}

/**
 * The sentence of a signature held to a statement (R-SIG-083), or null where the statement changes nothing: an entry without one, and
 * one that failed for another reason than its publisher, which keeps the sentence of R-SIG-035.
 */
export function publisherSentence(e: Pick<SignatureEntry, 'publisher' | 'state' | 'reason' | 'trust' | 'identity' | 'signer'>): string | null {
  const from = publishedFrom(e);
  if (!from) return null;
  if (e.state === 'invalid' && e.reason === 'publisher_mismatch') {
    const who = e.identity ?? e.signer;
    return who
      ? $localize`:@@sig.publisher.mismatch:Signed by ${who}:identity:, not by the publisher this package names.`
      : $localize`:@@sig.publisher.mismatch-key:Signed with a key, not by the publisher this package names.`;
  }
  if (e.state === 'unsupported' && e.reason === 'publisher_unknown') {
    return from.kind
      ? $localize`:@@sig.publisher.unknown:This package names a publisher of the kind ${from.kind}:kind:, which Quader does not compare, so who signed it is not checked.`
      : $localize`:@@sig.publisher.unknown-unread:This package names a publisher Quader cannot read, so who signed it is not checked.`;
  }
  if (e.state !== 'valid') return null;
  const trusted =
    e.trust?.state === 'public' || e.trust?.state === 'internal'
      ? $localize`:@@sig.entry.trusted-signer:A trust anchor knows the signer.`
      : $localize`:@@sig.entry.untrusted-signer:No trust anchor knows this signer.`;
  return `${heldSentence(from.kind)} ${trusted}`;
}

/**
 * The state of an artifact whose attestation names a publisher of a kind Quader does not compare (R-SIG-083): "Scheme not supported"
 * would blame the scheme, which Quader reads.
 */
export function unknownPublisherState(): { readonly word: string; readonly sentence: string } {
  return {
    word: $localize`:@@sig.state.publisher-unknown:Publisher not compared`,
    sentence: $localize`:@@sig.sentence.publisher-unknown:Its attestation names a publisher of a kind Quader does not compare, so it carries no badge.`,
  };
}

/** What a held statement says the certificate named, by the statement's kind (Q-SIG-463). */
function heldSentence(kind: string): string {
  switch (kind) {
    case 'Google':
      return $localize`:@@sig.publisher.held-account:Signed by the account its publisher names.`;
    case 'npm':
      return $localize`:@@sig.publisher.held-repository:Signed by a workflow of the repository this package names.`;
    default:
      return $localize`:@@sig.publisher.held:Signed by the workflow its publisher names.`;
  }
}

/** A repository's address in words: github.com's and gitlab.com's by their forge and path, any other by its host and path. */
function repositoryWords(href: string): string {
  const u = new URL(href);
  const path = u.pathname.replace(/^\/+|(?<!\/)\/+$/g, '');
  if (u.host === 'github.com') return `GitHub · ${path}`;
  if (u.host === 'gitlab.com') return `GitLab · ${path}`;
  return `${u.host}/${path}`;
}

/** CircleCI's `vcs_origin` (`github.com/acme/tools`, with or without its scheme): the repository's path and its address. */
function vcsOrigin(origin: string): { readonly path: string; readonly href: string | null } | null {
  if (!origin) return null;
  const href = safeHttpUrl(/^[a-z]+:\/\//i.test(origin) ? origin : `https://${origin}`);
  if (!href) return { path: origin, href: null };
  return { path: new URL(href).pathname.replace(/^\/+|(?<!\/)\/+$/g, '') || origin, href };
}

/** The repository's page on a forge, or null where the statement names no repository. */
function forge(host: string, repository: string): string | null {
  return repository ? safeHttpUrl(`https://${host}/${repository.split('/').map(encodeURIComponent).join('/')}`) : null;
}

/** The forge's host of an OIDC issuer: its URL's host without GitHub's `token.actions.` (publisher.go `hostOf`). */
function hostOf(issuer: string): string {
  try {
    const host = new URL(issuer).host;
    return host ? host.replace(/^token\.actions\./, '') : issuer;
  } catch {
    return issuer;
  }
}

function claimsIssuer(p: Readonly<Record<string, unknown>>): string | null {
  const claims = p['claims'];
  if (!claims || typeof claims !== 'object') return null;
  const issuer = (claims as Record<string, unknown>)['issuer'];
  return typeof issuer === 'string' && issuer !== '' ? issuer : null;
}

function text(v: unknown): string {
  return typeof v === 'string' ? v : '';
}
