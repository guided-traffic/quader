import { Component, computed, inject, signal } from '@angular/core';
import { ApiError } from '../../api/problem';
import { NewSignatureAnchor, SIGNATURE_ANCHOR_KINDS, SignatureAnchor, SignatureAnchorKind, SignaturesApi } from '../../api/signatures-api';
import { Notifier } from '../../core/notifier';
import { SelectField, SelectOption, TextField } from '../access/fields';
import { ErrorNotice } from '../error-notice';
import { asApiError } from '../paged-resource';
import { Checkbox } from '../ui/checkbox';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../ui/dialog';
import { Disclosure } from '../ui/disclosure';
import { anchorKindWords } from '../../views/signatures/signature-words';
import { Busy } from '../ui/busy';
import { AgentMark } from '../agent-fill';
import { FillField, agentFill, text } from '../agent-fill-map';
import { DraftStore, privateKeyFields } from '../drafts';
import { NotKept } from '../not-kept';

/** The form's entries, kept as a draft of the page when the write needs a recent sign-in (R-API-007, R-UI-042): public material alone. */
export interface AnchorDraft {
  readonly kind: SignatureAnchorKind;
  readonly title: string;
  readonly key: string;
  readonly keyEdited: boolean;
  readonly certificates: string;
  readonly use: string;
  readonly subjectO: string;
  readonly subjectOU: string;
  readonly subjectCN: string;
  readonly subjectC: string;
  readonly sans: string;
  readonly openpgpKeys: string;
  readonly pem: string;
  readonly keyid: string;
  readonly expires: string;
  readonly issuer: string;
  readonly identity: string;
  readonly identityPattern: boolean;
  readonly trustRoot: string;
  readonly trustedRoot: string;
  readonly note: string;
  /** The fields that held a private key and are empty in the draft (R-UI-043). */
  readonly lost: readonly string[];
}

/** The section of the page under which the draft waits: the signing identity keeps its own on the same page. */
export const ANCHOR_DRAFT = 'anchor';

/** Where the anchor is created: the installation's (`project` null) or a project's; `draft` fills the form again after a sign-in. */
export interface AnchorDialogData {
  readonly project: string | null;
  readonly draft?: AnchorDraft;
}

/** The key an anchor's title suggests: lower-case words joined by hyphens, as the key's grammar wants (R-SIG-015). */
export function keyOf(title: string): string {
  return title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|(?<!-)-+$/g, '')
    .slice(0, 64)
    .replace(/(?<!-)-+$/g, '');
}

/**
 * **Add trust anchor** (R-SIG-015, R-SIG-036, R-SIG-037): the first field is the kind, and the fields follow it. A CA certificate takes
 * its PEM certificates, and behind **More options** its use (code signing, the default, or timestamping) and a restriction of the leaf's
 * subject; an OpenPGP key its armored public keys; a public key its PEM key with npm's key ID and an expiry; a Sigstore identity the
 * OIDC issuer, the identity as an exact value or a pattern, and the trust root (the public one, or a private Sigstore's `trusted_root.json`).
 * The server checks the material on save (422 at the member, a private key refused as `secret_material`), and its answer stands under
 * the field. The key follows the title until it is edited. The write needs a recent sign-in: the entries wait as a draft of the page,
 * which opens the dialog with them again after it (Q-API-1400).
 */
@Component({
  selector: 'quader-anchor-dialog',
  imports: [AgentMark, Busy, Checkbox, DialogClose, DialogTitle, Disclosure, ErrorNotice, NotKept, SelectField, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="createSignatureAnchor createProjectSignatureAnchor">{{ heading }}</h2>
    <form data-agent-form="createSignatureAnchor createProjectSignatureAnchor" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (otherError(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-select-field i18n-label="@@sig.form.kind" label="Kind" name="kind" [options]="kindOptions" [value]="kind()" (valueChange)="setKind($event)" />
        <quader-agent-mark [on]="marks.has('kind')" />
        <quader-text-field width="name" i18n-label="@@sig.form.title" label="Title" name="title" [value]="title()" (valueChange)="setTitle($event)" [required]="true" [refusal]="error()" pointer="/title"
          i18n-hint="@@sig.form.title-hint" hint="The name shown at the signatures this anchor knows." />
        @if (lost.includes('title') && title() === '') {
          <quader-not-kept data-field="title" />
        }
        <quader-agent-mark [on]="marks.has('title')" />
        <quader-text-field width="name" i18n-label="@@sig.form.key" label="Key" name="key" [value]="key()" (valueChange)="setKey($event)" [required]="true" [refusal]="error()" pointer="/key"
          i18n-hint="@@sig.form.key-hint" hint="Lower-case letters, digits and hyphens; unique among the anchors." />
        <quader-agent-mark [on]="marks.has('key')" />

        @switch (kind()) {
          @case ('ca') {
            <quader-text-field width="full" type="textarea" [keyBlock]="true" i18n-label="@@sig.form.certificates" label="Certificates (PEM)" name="certificates" [(value)]="certificates" [required]="true"
              [refusal]="error()" pointer="/ca/certificates" i18n-hint="@@sig.form.certificates-hint" hint="1 to 16&nbsp;CA certificates, or the signer's own certificate to pin it." />
            @if (lost.includes('certificates') && certificates() === '') {
              <quader-not-kept data-field="certificates" />
            }
            <quader-disclosure [inline]="true" i18n-heading="@@sig.form.more" heading="More options" [(expanded)]="moreOpen">
              <quader-select-field i18n-label="@@sig.form.use" label="Use" name="use" [options]="useOptions" [(value)]="use" />
              <p class="hint" i18n="@@sig.form.subject-hint">Only signers whose certificate subject has these values (all optional):</p>
              <div class="row">
                <quader-text-field width="name" label="O" name="subjectO" [(value)]="subjectO" [refusal]="error()" pointer="/ca/subject/O" />
                <quader-text-field width="name" label="OU" name="subjectOU" [(value)]="subjectOU" [refusal]="error()" pointer="/ca/subject/OU" />
                <quader-text-field width="name" label="CN" name="subjectCN" [(value)]="subjectCN" [refusal]="error()" pointer="/ca/subject/CN" />
                <quader-text-field width="name" label="C" name="subjectC" [(value)]="subjectC" [refusal]="error()" pointer="/ca/subject/C" />
              </div>
              <quader-text-field width="full" type="textarea" i18n-label="@@sig.form.sans" label="Alternative names (patterns, one per line)" name="sans" [(value)]="sans"
                [refusal]="error()" pointer="/ca/subjectAltNames" />
              @if (lost.includes('sans') && sans() === '') {
                <quader-not-kept data-field="sans" />
              }
            </quader-disclosure>
            <quader-agent-mark [on]="marks.has('ca')" />
          }
          @case ('openpgp') {
            <quader-text-field width="full" type="textarea" [keyBlock]="true" i18n-label="@@sig.form.openpgp" label="Public keys (armored)" name="keys" [(value)]="openpgpKeys" [required]="true"
              [refusal]="error()" pointer="/openpgp/keys" i18n-hint="@@sig.form.openpgp-hint" hint="1 to 32&nbsp;public keys, as gpg --armor --export writes them." />
            @if (lost.includes('openpgpKeys') && openpgpKeys() === '') {
              <quader-not-kept data-field="openpgpKeys" />
            }
            <quader-agent-mark [on]="marks.has('openpgp')" />
          }
          @case ('public-key') {
            <quader-text-field width="full" type="textarea" [keyBlock]="true" i18n-label="@@sig.form.pem" label="Public key (PEM)" name="pem" [(value)]="pem" [required]="true"
              [refusal]="error()" pointer="/publicKey/keys/0/pem" />
            @if (lost.includes('pem') && pem() === '') {
              <quader-not-kept data-field="pem" />
            }
            <quader-text-field width="full" i18n-label="@@sig.form.keyid" label="Key ID (optional)" name="keyid" [(value)]="keyid" [refusal]="error()" pointer="/publicKey/keys/0/keyid"
              i18n-hint="@@sig.form.keyid-hint" hint="npm's key ID, SHA256: and the key's digest in base64." />
            <quader-text-field width="bytes" type="date" i18n-label="@@sig.form.expires" label="Expires (optional)" name="expires" [(value)]="expires"
              [refusal]="error()" pointer="/publicKey/keys/0/expires" />
            <quader-agent-mark [on]="marks.has('publicKey')" />
          }
          @case ('sigstore') {
            <quader-text-field width="full" i18n-label="@@sig.form.issuer" label="OIDC issuer" name="issuer" [(value)]="issuer" [required]="true" [refusal]="error()" pointer="/sigstore/issuer"
              i18n-hint="@@sig.form.issuer-hint" hint="The issuer of the CI's identity tokens, such as your GitLab's address." />
            <quader-text-field width="full" i18n-label="@@sig.form.identity" label="Identity" name="identity" [(value)]="identity" [required]="true"
              [refusal]="error()" [pointer]="identityPattern() ? '/sigstore/identityPattern' : '/sigstore/identity'" />
            <quader-checkbox [checked]="identityPattern()" (checkedChange)="identityPattern.set($event)">
              <ng-container i18n="@@sig.form.pattern">The identity is a pattern (a regular expression of the whole identity)</ng-container>
            </quader-checkbox>
            <quader-select-field i18n-label="@@sig.form.root" label="Trust root" name="trustRoot" [options]="rootOptions" [(value)]="trustRoot" />
            @if (trustRoot() === 'own') {
              <quader-text-field width="full" type="textarea" i18n-label="@@sig.form.trusted-root" label="Trusted root (trusted_root.json)" name="trustedRoot" [value]="trustedRoot()"
                (valueChange)="trustedRoot.set($event); trustedRootError.set(null)"
                [required]="true" [error]="trustedRootError()" [refusal]="error()" pointer="/sigstore/trustedRoot" />
              @if (lost.includes('trustedRoot') && trustedRoot() === '') {
                <quader-not-kept data-field="trustedRoot" />
              }
            }
            <quader-agent-mark [on]="marks.has('sigstore')" />
          }
        }
        <quader-text-field width="full" type="textarea" i18n-label="@@sig.form.note" label="Note (optional)" name="note" [(value)]="note" [refusal]="error()" pointer="/note" />
        @if (lost.includes('note') && note() === '') {
          <quader-not-kept data-field="note" />
        }
        <quader-agent-mark [on]="marks.has('note')" />
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@sig.form.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@sig.form.submit">Add trust anchor</button>
      </div>
    </form>
  `,
  styleUrl: '../access/access.scss',
  styles: `
    .row {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      column-gap: var(--quader-space-4);
    }
    @media (max-width: 40rem) {
      .row {
        grid-template-columns: minmax(0, 1fr);
      }
    }
    .hint {
      margin-block: 0 var(--quader-space-2);
    }
  `,
})
export class AnchorDialog {
  private readonly api = inject(SignaturesApi);
  private readonly ref = inject<DialogRef<SignatureAnchor, AnchorDialog>>(DialogRef);
  private readonly notifier = inject(Notifier);
  private readonly data = inject<AnchorDialogData | null>(DIALOG_DATA, { optional: true });
  private readonly drafts = inject(DraftStore);
  private readonly draft = this.data?.draft;
  /** The fields the draft left empty, until they are filled again. */
  protected readonly lost = this.draft?.lost ?? [];

  protected readonly heading = this.data?.project
    ? $localize`:@@sig.form.heading-project:Add a trust anchor to this project`
    : $localize`:@@sig.form.heading:Add trust anchor`;
  protected readonly kindOptions: readonly SelectOption[] = SIGNATURE_ANCHOR_KINDS.map((k) => ({ value: k, label: anchorKindWords(k) }));
  protected readonly useOptions: readonly SelectOption[] = [
    { value: 'codeSigning', label: $localize`:@@sig.form.use-code:Code signing` },
    { value: 'timestamping', label: $localize`:@@sig.form.use-timestamping:Timestamping` },
  ];
  protected readonly rootOptions: readonly SelectOption[] = [
    { value: 'public', label: $localize`:@@sig.form.root-public:The public Sigstore` },
    { value: 'own', label: $localize`:@@sig.form.root-own:Our own Sigstore` },
  ];

  protected readonly kind = signal<SignatureAnchorKind>(this.draft?.kind ?? 'ca');
  protected readonly title = signal(this.draft?.title ?? '');
  protected readonly key = signal(this.draft?.key ?? '');
  private readonly keyEdited = signal(this.draft?.keyEdited ?? false);
  protected readonly certificates = signal(this.draft?.certificates ?? '');
  protected readonly use = signal(this.draft?.use ?? 'codeSigning');
  protected readonly subjectO = signal(this.draft?.subjectO ?? '');
  protected readonly subjectOU = signal(this.draft?.subjectOU ?? '');
  protected readonly subjectCN = signal(this.draft?.subjectCN ?? '');
  protected readonly subjectC = signal(this.draft?.subjectC ?? '');
  protected readonly sans = signal(this.draft?.sans ?? '');
  protected readonly openpgpKeys = signal(this.draft?.openpgpKeys ?? '');
  protected readonly pem = signal(this.draft?.pem ?? '');
  protected readonly keyid = signal(this.draft?.keyid ?? '');
  protected readonly expires = signal(this.draft?.expires ?? '');
  protected readonly issuer = signal(this.draft?.issuer ?? '');
  protected readonly identity = signal(this.draft?.identity ?? '');
  protected readonly identityPattern = signal(this.draft?.identityPattern ?? false);
  protected readonly trustRoot = signal(this.draft?.trustRoot ?? 'public');
  protected readonly trustedRoot = signal(this.draft?.trustedRoot ?? '');
  protected readonly note = signal(this.draft?.note ?? '');
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The check of the trusted root at the last submit; an edit of the root clears it, and the next submit checks again. */
  protected readonly trustedRootError = signal<string | null>(null);
  /** **More options** of a CA certificate, opened where the assistant (R-AGENT-014) or a draft set one of its fields. */
  protected readonly moreOpen = signal(
    this.use() !== 'codeSigning' || this.lost.includes('sans') || [this.subjectO(), this.subjectOU(), this.subjectCN(), this.subjectC(), this.sans()].some((v) => v !== ''),
  );
  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014): the kind first, since the fields follow it; the title before the key, which
   * follows the title until it is set; each kind's material as the API's member of that kind. The server checks the material on save
   * and refuses a private key, and the person adds the anchor.
   */
  protected readonly marks = agentFill(
    this.data?.project ? 'createProjectSignatureAnchor' : 'createSignatureAnchor',
    {
      kind: {
        read: () => this.kind(),
        write: (v) => {
          if (!(SIGNATURE_ANCHOR_KINDS as readonly unknown[]).includes(v)) return `one of ${SIGNATURE_ANCHOR_KINDS.join(', ')}`;
          this.setKind(v as string);
          return null;
        },
      },
      title: this.textField(() => this.title(), (v) => this.setTitle(v), 128),
      key: this.textField(() => this.key(), (v) => this.setKey(v), 64),
      ca: this.material('ca', () => this.anchor()?.ca, (v) => this.fillCa(v)),
      openpgp: this.material('openpgp', () => this.anchor()?.openpgp, (v) => this.fillOpenpgp(v)),
      publicKey: this.material('public-key', () => this.anchor()?.publicKey, (v) => this.fillPublicKey(v)),
      sigstore: this.material('sigstore', () => this.sigstoreRead(), (v) => this.fillSigstore(v)),
      note: text(this.note, { max: 1024 }),
    },
    {
      // The values the turn carries leave the field's sentence as it stands: anchor() says it of a trusted root that is no JSON.
      values: () => {
        const said = this.trustedRootError();
        const anchor = this.anchor();
        this.trustedRootError.set(said);
        return anchor ?? {};
      },
      missing: (member) => (member === 'enabled' ? 'A new anchor is enabled; the user disables it in its list.' : `The anchor has no field for ${member}.`),
    },
  );
  /** A refusal that names no field of the form stands at the top. */
  protected readonly otherError = computed(() => {
    const e = this.error();
    return e && e.refusedFields.size === 0 ? e : null;
  });

  /** A text the form sets through its own act (the key follows the title). */
  private textField(read: () => string, write: (v: string) => void, max: number): FillField {
    return {
      read,
      write: (v) => {
        if (typeof v !== 'string' || v.length > max) return `a text of at most ${max} characters`;
        write(v);
        return null;
      },
    };
  }

  /** The material of one kind: an object, filled while the form shows that kind; `fill` answers what it takes, or null once set. */
  private material(kind: SignatureAnchorKind, read: () => unknown, fill: (v: Readonly<Record<string, unknown>>) => string | null): FillField {
    return {
      read,
      write: (v) => {
        if (this.kind() !== kind) return `no value unless the kind is ${kind}`;
        if (typeof v !== 'object' || v === null || Array.isArray(v)) return 'an object';
        return fill(v as Readonly<Record<string, unknown>>);
      },
    };
  }

  /** What the form holds of a Sigstore identity, without parsing the trusted root (`anchor()` says when it is no JSON). */
  private sigstoreRead(): unknown {
    return { issuer: this.issuer(), identity: this.identity(), identityPattern: this.identityPattern(), trustRoot: this.trustRoot(), trustedRoot: this.trustedRoot() };
  }

  private fillCa(v: Readonly<Record<string, unknown>>): string | null {
    const subject = (v['subject'] ?? {}) as Record<string, unknown>;
    const fits =
      onlyMembers(v, ['certificates', 'use', 'subject', 'subjectAltNames']) &&
      optionalText(v['certificates']) &&
      (v['use'] === undefined || v['use'] === 'codeSigning' || v['use'] === 'timestamping') &&
      typeof subject === 'object' &&
      onlyMembers(subject, ['O', 'OU', 'CN', 'C']) &&
      Object.values(subject).every((x) => typeof x === 'string') &&
      (v['subjectAltNames'] === undefined || isTexts(v['subjectAltNames']));
    if (!fits) return 'an object of certificates (PEM), use (codeSigning or timestamping), subject (O, OU, CN, C) and subjectAltNames (a list of patterns)';
    if (typeof v['certificates'] === 'string') this.certificates.set(v['certificates']);
    if (typeof v['use'] === 'string') this.use.set(v['use']);
    if (v['subject'] !== undefined) {
      this.subjectO.set((subject['O'] as string | undefined) ?? '');
      this.subjectOU.set((subject['OU'] as string | undefined) ?? '');
      this.subjectCN.set((subject['CN'] as string | undefined) ?? '');
      this.subjectC.set((subject['C'] as string | undefined) ?? '');
    }
    if (v['subjectAltNames'] !== undefined) this.sans.set((v['subjectAltNames'] as string[]).join('\n'));
    if (v['use'] !== undefined || v['subject'] !== undefined || v['subjectAltNames'] !== undefined) this.moreOpen.set(true);
    return null;
  }

  private fillOpenpgp(v: Readonly<Record<string, unknown>>): string | null {
    if (!onlyMembers(v, ['keys']) || !optionalText(v['keys'])) return 'an object of keys, the armored public keys';
    if (typeof v['keys'] === 'string') this.openpgpKeys.set(v['keys']);
    return null;
  }

  private fillPublicKey(v: Readonly<Record<string, unknown>>): string | null {
    const keys = v['keys'];
    const key = (Array.isArray(keys) && keys.length === 1 ? keys[0] : null) as Record<string, unknown> | null;
    const fits =
      onlyMembers(v, ['keys']) &&
      key !== null &&
      typeof key === 'object' &&
      onlyMembers(key, ['pem', 'keyid', 'expires']) &&
      optionalText(key['pem']) &&
      optionalText(key['keyid']) &&
      (key['expires'] === undefined || (typeof key['expires'] === 'string' && /^\d{4}-\d{2}-\d{2}/.test(key['expires'])));
    if (!fits) return 'an object of keys, a list of one key with pem, keyid and expires (a date)';
    if (typeof key['pem'] === 'string') this.pem.set(key['pem']);
    if (typeof key['keyid'] === 'string') this.keyid.set(key['keyid']);
    if (typeof key['expires'] === 'string') this.expires.set(key['expires'].slice(0, 10));
    return null;
  }

  private fillSigstore(v: Readonly<Record<string, unknown>>): string | null {
    const root = v['trustedRoot'];
    const fits =
      onlyMembers(v, ['issuer', 'identity', 'identityPattern', 'trustRoot', 'trustedRoot']) &&
      optionalText(v['issuer']) &&
      optionalText(v['identity']) &&
      optionalText(v['identityPattern']) &&
      !(v['identity'] !== undefined && v['identityPattern'] !== undefined) &&
      (v['trustRoot'] === undefined || v['trustRoot'] === 'public' || v['trustRoot'] === 'own') &&
      (root === undefined || (typeof root === 'object' && root !== null && !Array.isArray(root)));
    if (!fits) return 'an object of issuer, identity or identityPattern, trustRoot (public or own) and trustedRoot (the JSON document of an own Sigstore)';
    if (typeof v['issuer'] === 'string') this.issuer.set(v['issuer']);
    if (typeof v['identity'] === 'string') {
      this.identity.set(v['identity']);
      this.identityPattern.set(false);
    }
    if (typeof v['identityPattern'] === 'string') {
      this.identity.set(v['identityPattern']);
      this.identityPattern.set(true);
    }
    if (typeof v['trustRoot'] === 'string') this.trustRoot.set(v['trustRoot']);
    if (root !== undefined) {
      this.trustRoot.set('own');
      this.trustedRoot.set(JSON.stringify(root, null, 2));
    }
    return null;
  }

  protected setKind(value: string): void {
    this.kind.set(value as SignatureAnchorKind);
    this.error.set(null);
  }

  protected setTitle(value: string): void {
    this.title.set(value);
    if (!this.keyEdited()) this.key.set(keyOf(value));
  }

  protected setKey(value: string): void {
    this.key.set(value);
    this.keyEdited.set(true);
  }

  /** The anchor the form describes, or null when a private trusted root is no JSON. */
  protected anchor(): NewSignatureAnchor | null {
    const base = { key: this.key().trim(), title: this.title().trim(), kind: this.kind(), enabled: true, ...(this.note().trim() ? { note: this.note().trim() } : {}) };
    const lines = (text: string): string[] => text.split('\n').map((l) => l.trim()).filter((l) => l !== '');
    switch (this.kind()) {
      case 'ca': {
        const subject = Object.fromEntries(
          (
            [
              ['O', this.subjectO()],
              ['OU', this.subjectOU()],
              ['CN', this.subjectCN()],
              ['C', this.subjectC()],
            ] as const
          )
            .map(([k, v]) => [k, v.trim()] as const)
            .filter(([, v]) => v !== ''),
        );
        const patterns = lines(this.sans());
        return {
          ...base,
          ca: {
            certificates: this.certificates(),
            use: this.use() === 'timestamping' ? 'timestamping' : 'codeSigning',
            ...(Object.keys(subject).length > 0 ? { subject } : {}),
            ...(patterns.length > 0 ? { subjectAltNames: patterns } : {}),
          },
        };
      }
      case 'openpgp':
        return { ...base, openpgp: { keys: this.openpgpKeys() } };
      case 'public-key': {
        const keyid = this.keyid().trim();
        const expires = this.expires().trim();
        return { ...base, publicKey: { keys: [{ pem: this.pem(), ...(keyid ? { keyid } : {}), ...(expires ? { expires: `${expires}T00:00:00Z` } : {}) }] } };
      }
      default: {
        const who = this.identity().trim();
        const own = this.trustRoot() === 'own';
        let trustedRoot: Record<string, unknown> | undefined;
        this.trustedRootError.set(null);
        if (own) {
          try {
            const parsed: unknown = JSON.parse(this.trustedRoot());
            if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) throw new Error('not an object');
            trustedRoot = parsed as Record<string, unknown>;
          } catch {
            this.trustedRootError.set($localize`:@@sig.form.trusted-root-json:This is not a JSON document. Paste the whole trusted_root.json of your Sigstore.`);
            return null;
          }
        }
        return {
          ...base,
          sigstore: {
            issuer: this.issuer().trim(),
            ...(this.identityPattern() ? { identityPattern: who } : { identity: who }),
            trustRoot: own ? 'own' : 'public',
            ...(trustedRoot ? { trustedRoot } : {}),
          },
        };
      }
    }
  }

  /** The entries as the draft holds them. */
  private entries(): AnchorDraft {
    const entries = {
      kind: this.kind(),
      title: this.title(),
      key: this.key(),
      keyEdited: this.keyEdited(),
      certificates: this.certificates(),
      use: this.use(),
      subjectO: this.subjectO(),
      subjectOU: this.subjectOU(),
      subjectCN: this.subjectCN(),
      subjectC: this.subjectC(),
      sans: this.sans(),
      openpgpKeys: this.openpgpKeys(),
      pem: this.pem(),
      keyid: this.keyid(),
      expires: this.expires(),
      issuer: this.issuer(),
      identity: this.identity(),
      identityPattern: this.identityPattern(),
      trustRoot: this.trustRoot(),
      trustedRoot: this.trustedRoot(),
      note: this.note(),
    };
    const lost = privateKeyFields(entries);
    // The key suggested by a title that held a private key repeats its first characters.
    return { ...entries, key: lost.includes('title') && !this.keyEdited() ? '' : entries.key, lost };
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    const anchor = this.anchor();
    if (!anchor) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const project = this.data?.project ?? null;
      const created = project ? await this.api.createProjectAnchor(project, anchor) : await this.api.createAnchor(anchor);
      this.notifier.status($localize`:@@sig.form.created:Trust anchor added. Signatures it knows are judged again in the background.`);
      this.ref.close(created);
    } catch (e) {
      const error = asApiError(e);
      this.error.set(error);
      if (error.code === 'reauthentication_required') this.drafts.keep(this.entries(), ANCHOR_DRAFT);
    } finally {
      this.busy.set(false);
    }
  }
}

/** An object holds no member beside `names`. */
function onlyMembers(v: object, names: readonly string[]): boolean {
  return Object.keys(v).every((k) => names.includes(k));
}

function optionalText(v: unknown): boolean {
  return v === undefined || typeof v === 'string';
}

function isTexts(v: unknown): boolean {
  return Array.isArray(v) && v.every((x) => typeof x === 'string');
}
