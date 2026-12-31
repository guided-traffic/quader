import { NgTemplateOutlet } from '@angular/common';
import { failureMayPass, noneOnRefusal } from '../../shared/none-on-refusal';
import { Component, DestroyRef, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { Guide, GuidesApi } from '../../api/guides-api';
import { ClientSnippet } from '../../api/packages-api';
import { ClientSetupReads } from '../../api/package-reads';
import { ApiError } from '../../api/problem';
import { RepositoriesApi, isConsumerView, repoRef } from '../../api/repositories-api';
import { SignaturesApi } from '../../api/signatures-api';
import { CreateTokenRequest, TokensApi } from '../../api/tokens-api';
import { DOCS_SERVED, docHref } from '../../core/help-topics';
import { repositoryCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { systemClosed } from '../../core/system-clients';
import { systemSetupSentence } from '../upstream/upstream-words';
import { AddressField } from '../../shared/address-field';
import { CodeWindow } from '../../shared/code/code-window';
import { ErrorNotice } from '../../shared/error-notice';
import { formatAccent } from '../../shared/format-accent';
import { FormatIconView } from '../../shared/format-icon';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { Disclosure } from '../../shared/ui/disclosure';
import { PageHeader } from '../../shared/ui/page-header';
import { VisibilityIcon } from '../../shared/ui/visibility-level';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { GuideView } from '../guides/guide-view';
import { classIcon, classLabel, classTip, isSystemOnly } from '../repositories/repository-class';
import { Tooltip } from '../../shared/ui/tooltip';
import { Help } from '../../shared/ui/help';
import { ServerAddress } from '../../core/server-address';
import { Destination, bastionDestinations, destinationLabel, mainDestinationLabel, sameDestination } from '../../views/packages/destinations';
import { SnippetText, clientLabel, snippetText } from './clients';
import { SetupFlowArt } from './setup-flow-art';
import { SetupSteps } from '../../views/setup/setup-steps';
import { clientsElsewhere, noTokenHere, publishNowhere } from '../../views/setup/clients-elsewhere';
import { Sentence } from '../../shared/sentence';
import { checkTokenShape, TokenShape } from './token-shape';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';

/** How the snippets get their credential (R-UI-122): the variable QUADER_TOKEN, or a token written into them. */
export type CredentialMode = 'env' | 'paste';

/** The literal the server puts into a snippet where the browser inserts the token (R-API-030). */
export const TOKEN_PLACEHOLDER = '{{token}}';

/** Replaces every placeholder in the browser. The replacement is literal: `$&` in a token means nothing. */
export function fillToken(content: string, token: string | null): string {
  return token === null ? content : content.split(TOKEN_PLACEHOLDER).join(token);
}

/**
 * A snippet with a token written into it: its text, and its marks, whose placeholder now stands for the token (R-API-030), so the
 * window still marks where the token is.
 */
export function fillSnippet(sn: ClientSnippet, token: string | null): ClientSnippet {
  if (token === null) return sn;
  return {
    ...sn,
    content: fillToken(sn.content, token),
    marks: sn.marks.map((m) => (m.kind === 'token' ? { ...m, text: fillToken(m.text, token) } : m)),
  };
}

/** The command that puts a token into the variable without the shell's history seeing it (R-UI-122). */
export const READ_TOKEN_COMMAND = 'read -rs QUADER_TOKEN && export QUADER_TOKEN';

/**
 * The steps of the page, in the order of the job (R-UI-121): the snippets of each are the client setup's tab of that name. Verify is the
 * last, and only there while the installation has a signing identity (signatures.md R-SIG-056, Q-SIG-71).
 */
type Step = 'configure' | 'install' | 'publish' | 'verify';

/** A path without the slashes around it: `/el10/x86_64/` is `el10/x86_64`. */
export function trimSlashes(path: string): string {
  let start = 0;
  let end = path.length;
  while (start < end && path[start] === '/') start++;
  while (end > start && path[end - 1] === '/') end--;
  return path.slice(start, end);
}

/**
 * Whether a folder is one an RPM snippet can name (formats/rpm.md R-RPM-002, the server's `SetupRoot`): at most 16 segments of letters,
 * digits, `._+~^-` and the variables of dnf (`$basearch`, `${releasever}`), none of them `.` or `..`. The server refuses any other.
 */
export function folderShape(folder: string): boolean {
  const segments = trimSlashes(folder).split('/');
  if (folder.length > 1024 || segments.length > 16) return false;
  return segments.every(
    (s) => s !== '' && s !== '.' && s !== '..' && s.length <= 255 && /^[A-Za-z0-9._+~^-]*$/.test(s.replace(/\$[a-z_]+|\$\{[a-z_]+\}/g, '')),
  );
}

/**
 * Set up client (R-UI-120 to R-UI-123, ADR-202): the client setup and the guide of a repository as one page. It opens from the
 * repository (`/projects/<project>/repositories/<key>/setup`), so the format, the class and the repository are known and asked
 * for nowhere; the client is one control where the format has several, and none where it has one. The job comes first: the
 * address and the picture of the flow, the token in one framed row with **Create a token** in place and **More options**, then the
 * snippets of Configure, Install and, for who may publish, Publish on a rail, each a window (Q-UI-800, Q-UI-801). The explanation
 * follows them under **Guide**, every section a closed row (R-UI-125). The same page without a repository is the guide of a class (`/guides/<format>/<class>`), whose addresses show
 * `<project>` and `<repository>`.
 *
 * Secrets (R-UI-043): the server never fills a token. A pasted token lives in a component signal, is written into the snippets
 * here only, is never put into a service, the URL or browser storage, and is gone when the route is left; it is checked for its
 * prefix, length and CRC-32 locally and sent nowhere. A token created on the page is shown once and kept the same way.
 */
/** The formats whose clients read a registry only at the root of a host: a repository's address is its bound host. */
const HOST_ROOT_FORMATS: ReadonlySet<string> = new Set(['terraform', 'ollama']);

@Component({
  selector: 'quader-client-setup',
  imports: [Busy, Loading, 
    NgTemplateOutlet,
    RouterLink,
    PageHeader,
    ErrorNotice,
    Disclosure,
    DistributionMark, VisibilityIcon,
    FormatIconView,
    AddressField,
    CodeWindow,
    SetupSteps,
    SetupFlowArt,
    GuideView,
    Sentence,
    Help,
    Tooltip,
  ],
  templateUrl: './client-setup.html',
  styleUrl: './client-setup.scss',
  // The format's accent, for the pictures of the page only: the flow and the line over a window's tab (Q-UI-803).
  host: { '[style.--quader-art-accent]': 'accent()' },
})
export class ClientSetupPage {
  private readonly setupApi = inject(ClientSetupReads);
  private readonly guidesApi = inject(GuidesApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly tokens = inject(TokensApi);
  private readonly serverAddress = inject(ServerAddress);
  private readonly signaturesApi = inject(SignaturesApi);
  private readonly router = inject(Router);
  protected readonly session = inject(SessionStore);

  /** The route parameters of a repository's page. */
  readonly project = input<string | undefined>();
  readonly key = input<string | undefined>();
  /** The route parameters of the guide of a class (`/guides/<format>/<class>`). */
  readonly format = input<string | undefined>();
  readonly class = input<string | undefined>();
  /** Query parameters: the client, and a Bastion's deployment to install from (R-BAS-007, R-BAS-135). */
  readonly client = input<string | undefined>();
  readonly bastion = input<string | undefined>();
  readonly address = input<string | undefined>();
  /** Query parameter: the folder below the repository the snippets name, for a format whose clients read one (formats/rpm.md R-RPM-025). */
  readonly folder = input<string | undefined>();

  protected readonly heading = $localize`:@@setup.heading:Set up client`;
  protected readonly moreHeading = $localize`:@@setup.more:More options`;
  protected readonly placeholder = TOKEN_PLACEHOLDER;
  protected readonly readCommand = READ_TOKEN_COMMAND;
  protected readonly copyTokenLabel = $localize`:@@setup.copy-token:Copy token`;
  protected readonly copyCommandLabel = $localize`:@@setup.copy-command:Copy command`;
  protected readonly tokenLabel = $localize`:@@setup.token.label:Token`;

  /** The repository of the page, `<project>/<key>`; null for the guide of a class. */
  protected readonly ref = computed(() => {
    const project = this.project();
    const key = this.key();
    return project && key ? repoRef(project, key) : null;
  });
  protected readonly anonymous = computed(() => this.session.state() === 'anonymous');
  /**
   * Whether the repository's client sends no token but signs with a key the user registers (Ollama, formats/ollama.md R-OLL-019): the
   * credential row then says where the key is registered, and offers no token.
   */
  protected readonly signsWithKey = computed(() => !!this.ref() && this.formatName() === 'ollama');
  /**
   * A system repository of the project `upstream` that answers no client now (`scanner-trivy`; `clamav` while ClamAV definition
   * updates is off): Quader's own work reads through it and every client's request is answered as for a repository that does not
   * exist (R-REPO-070, R-REPO-075), so the page says so and asks for no snippet (R-UI-190). `clamav` while it is on has the client
   * setup of R-CLAMAV-006 (Q-UI-908).
   */
  protected readonly systemRepository = systemClosed(() => this.ref());
  /** What Quader's own work does with the system repository, the note that stands in place of the setup (R-UI-190). */
  protected readonly systemNote = computed(() => systemSetupSentence(this.key()));

  protected readonly formats = resource({ loader: () => this.repositories.formats() });
  protected readonly loaded = resource({
    params: () => this.ref() ?? undefined,
    loader: ({ params }) => this.repositories.get(params),
  });
  protected readonly repository = computed(() => valueOf(this.loaded)?.value);
  protected readonly formatName = computed(() => (this.ref() ? this.repository()?.format : this.format()) ?? null);
  protected readonly accent = computed(() => formatAccent(this.formatName()));
  protected readonly descriptor = computed(
    () => (valueOf(this.formats) ?? []).find((f) => f.name === this.formatName() && f.clients.length > 0) ?? null,
  );
  protected readonly activeClass = computed(() => {
    if (this.ref()) return this.repository()?.class ?? null;
    const cls = this.class();
    return cls && (this.descriptor()?.classes as readonly string[] | undefined)?.includes(cls) ? cls : null;
  });
  /** The class the badge shows: System for a repository, or the guide of a class, of a system-only format (Q-UI-1203). */
  protected readonly shownClass = computed(() => {
    const cls = this.activeClass();
    return cls && isSystemOnly(this.formatName(), valueOf(this.formats)) ? 'system' : cls;
  });
  protected readonly classText = computed(() => classLabel(this.shownClass() ?? ''));
  protected readonly classTip = computed(() => classTip(this.shownClass() ?? ''));
  protected readonly classIcon = classIcon;
  protected readonly visibility = computed(() => this.repository()?.visibility?.artifacts ?? null);
  /**
   * VS Code extensions (formats/vsx.md R-VSX-024, R-VSX-005, R-VSX-006): in the token's place, the level an editor without a credential
   * needs, for every client but code-server, which sends the token; a warning while the repository is not public. Above the snippets, why
   * VS Code is not among the clients. A virtual repository's says that every member must be public too (R-VSX-033).
   */
  protected readonly vsx = computed(() => this.formatName() === 'vsx');
  protected readonly vsxSendsNoCredential = computed(() => this.vsx() && !!this.ref() && this.activeClient() !== 'code-server');
  /**
   * ovsx alone publishes, and only where the caller may (R-VSX-034): its token row stands beside the level line, its token is for the
   * publish, and it is read from the environment only, for the snippet names `OVSX_PAT` and never a value.
   */
  protected readonly vsxPublishes = computed(() => this.vsx() && this.activeClient() === 'ovsx' && this.publishTarget() !== null);
  protected readonly claimHeading = $localize`:@@setup.vsx.claim-heading:Protect your publisher name`;
  protected readonly vsxVirtual = computed(() => this.vsx() && this.activeClass() === 'virtual');
  /** The settings of the local repository a publish goes to, whose section Names holds the claims (R-REPO-023); null for who may not read them. */
  protected readonly vsxClaims = computed(() => {
    const target = this.vsxPublishes() && this.canReadConfig() ? this.publishTarget() : null;
    return target ? [...repositoryCommands(target), 'settings'] : null;
  });
  protected readonly vsxNotPublic = computed(() => !!this.ref() && this.visibility() !== null && this.visibility() !== 'public');
  protected readonly exposureDoc = inject(DOCS_SERVED) ? docHref('operate/endpoints', 'exposure-rules') : null;
  protected readonly disabled = computed(() => {
    const r = this.repository();
    return r !== undefined && !isConsumerView(r) && (r.disabled ?? false);
  });
  protected readonly repositoryLink = computed(() => {
    const ref = this.ref();
    return ref ? repositoryCommands(ref) : null;
  });

  // ---- The repository's signature gate (R-SIG-074) ----

  /** The accepted references `<scope>/<key>` of a gated repository; null while its gate is off or the document is the reduced view. */
  private readonly gateRefs = computed<readonly string[] | null>(() => {
    const r = this.repository();
    if (!r || isConsumerView(r) || r.signatures?.onlyVerified !== true) return null;
    return r.signatures.anchors ?? [];
  });
  /** A gated repository read in the reduced view of R-REPO-010: its reader learns that the gate is on, not which anchors it accepts. */
  protected readonly gatedUnnamed = computed(() => {
    const r = this.repository();
    return r !== undefined && isConsumerView(r) && r.signatureGate;
  });
  /** The titles of the scope's anchors, read only for a repository with chosen anchors; a reference without one stays as it is. */
  private readonly anchorTitles = resource({
    params: () => {
      const refs = this.gateRefs();
      const project = this.project();
      return refs && refs.length > 0 && project ? { project } : undefined;
    },
    loader: async ({ params }): Promise<ReadonlyMap<string, string>> => {
      try {
        const list = await this.signaturesApi.projectAnchors(params.project);
        return new Map([...list.installation, ...list.items].map((a) => [`${a.scope}/${a.key}`, a.title]));
      } catch (e) {
        // A failure that may pass is read again with the page (R-UI-216); a refusal leaves the references as they are.
        if (failureMayPass(e)) throw e;
        return new Map();
      }
    },
  });
  protected readonly gated = computed<readonly string[] | null>(() => {
    const refs = this.gateRefs();
    if (refs === null) return null;
    const titles = valueOf(this.anchorTitles) ?? new Map<string, string>();
    return refs.map((r) => titles.get(r) ?? r);
  });

  /** The format's clients (`GET /api/v1/formats`); a format with one client asks nothing (Q-UI-482). */
  protected readonly clients = computed(() => this.descriptor()?.clients ?? []);
  /** A client by the UI's name, in the reader's words (R-UI-272). */
  protected clientName(id: string, served: string): string {
    return clientLabel(this.formatName() ?? '', id, served);
  }
  protected readonly activeClient = computed<string | null>(() => {
    const ids = this.clients().map((c) => c.id);
    const given = this.client();
    return given && ids.includes(given) ? given : (ids[0] ?? null);
  });

  // ---- Install from (R-BAS-007, R-UI-016, Q-UI-1656) ----

  /** The Bastion of the query: a repository's page only. */
  protected readonly activeBastion = computed<string | null>(() => (this.ref() ? this.bastion()?.trim() || null : null));
  /** The deployment of the query's Bastion: its `address`, or none, which the server answers on the Bastion's first address. */
  private readonly givenAddress = computed<string | null>(() => (this.activeBastion() ? this.address()?.trim() || null : null));
  /**
   * The places to install from besides this installation: every deployment of every Bastion that distributes the repository and is not
   * disabled, from the repository's member `bastions`, which every reader reads. A Bastion named in a link that offers none stands as
   * one more choice, so the select shows what the snippets are for; the notice says why it answers none.
   */
  protected readonly targets = computed<readonly Destination[]>(() => {
    const offered = bastionDestinations(this.repository()?.bastions);
    const bastion = this.activeBastion();
    if (bastion === null) return offered;
    const address = this.givenAddress();
    const named = offered.some((d) => d.bastion === bastion && (address === null || sameDestination(d, { bastion, address })));
    return named ? offered : [...offered, { bastion, address: address ?? '' }];
  });
  /** The chosen place: the query's Bastion at its address, or its first offered one; null: this installation. */
  protected readonly activeTarget = computed<Destination | null>(() => {
    const bastion = this.activeBastion();
    if (bastion === null) return null;
    const address = this.givenAddress();
    return this.targets().find((d) => d.bastion === bastion && (address === null || d.address === '' || sameDestination(d, { bastion, address }))) ?? null;
  });
  /** The select stands only while the repository is distributed through a Bastion that has an address, or the link names one. */
  protected readonly showTarget = computed(() => this.targets().length > 0);
  private readonly mainBase = resource({
    params: () => (this.showTarget() ? true : undefined),
    // The host only names the option: without it the option says "This installation". A failure that may pass is read again by
    // itself (R-UI-216), a refusal is "none".
    loader: () => noneOnRefusal(this.serverAddress.baseUrl()),
  });
  protected readonly mainLabel = computed(() => mainDestinationLabel(valueOf(this.mainBase) ?? null));
  protected readonly targetLabel = destinationLabel;
  protected readonly targetName = $localize`:@@setup.step.target:Install from`;
  protected readonly targetHelp = $localize`:@@setup.target.help:A Bastion serves this repository outside your network, read only: it has no publish snippets, and the same token signs in.`;

  protected readonly mode = signal<CredentialMode>('env');
  /** Whether More options is open; a choice inside it keeps it open while the page lives. */
  protected readonly moreOpen = signal(false);
  protected readonly offerMore = computed(() => this.ref() !== null && !this.anonymous() && !this.vsxPublishes());

  protected readonly credentials = computed<'none' | 'env' | 'placeholder'>(() =>
    this.anonymous() ? 'none' : this.mode() === 'paste' ? 'placeholder' : 'env',
  );
  /** The snippets of a repository (R-API-030): the credential mode and the Bastion are the page's. */
  protected readonly setupAnswer = resource({
    params: () => {
      const repository = this.ref();
      const client = this.activeClient();
      if (!repository || !client || !this.repository() || this.systemRepository()) return undefined;
      return { repository, client, credentials: this.credentials(), bastion: this.activeBastion(), address: this.givenAddress(), root: this.activeFolder() };
    },
    loader: ({ params }) =>
      this.setupApi.get(params.repository, {
        client: params.client,
        credentials: params.credentials,
        ...(params.bastion ? { bastion: params.bastion } : {}),
        ...(params.bastion && params.address ? { address: params.address } : {}),
        ...(params.root !== null ? { root: params.root } : {}),
      }),
  });
  protected readonly setup = computed(() => valueOf(this.setupAnswer));

  // ---- The folder a client reads (formats/rpm.md R-RPM-025, Q-UI-2359) ----

  /** The query's folder when it is one a snippet can name; null: the server's choice. */
  protected readonly activeFolder = computed<string | null>(() => {
    const given = this.folder()?.trim();
    return given !== undefined && given !== '' && folderShape(given) ? given : null;
  });
  /** The folders to pick from, as the answer offers them; null for a repository whose clients read it at its address alone. */
  protected readonly folders = computed<readonly string[] | null>(() => this.setup()?.roots ?? null);
  /** The folder the snippets name, as the field shows it. */
  protected readonly shownFolder = computed(() => this.setup()?.root ?? '');
  /** A folder typed into the field that no snippet can name: said under the field, and not sent. */
  protected readonly folderError = signal(false);
  protected readonly folderLabel = $localize`:@@setup.folder:Folder`;
  protected readonly folderHelp = $localize`:@@setup.folder.help:The folder below the repository the client reads, as the repository's folders are named; dnf and zypper fill in variables such as $releasever and $basearch.`;
  /** The guide (R-API-053, R-API-070): of the repository, or of the class; it describes this installation, not a Bastion. */
  protected readonly guideAnswer = resource({
    params: () => {
      const client = this.activeClient();
      if (!client || this.activeBastion() || this.systemRepository()) return undefined;
      const ref = this.ref();
      if (ref) return this.repository() ? { ref, format: '', cls: '', client } : undefined;
      const format = this.descriptor()?.name;
      const cls = this.activeClass();
      return format && cls ? { ref: null, format, cls, client } : undefined;
    },
    loader: ({ params }): Promise<Guide> =>
      params.ref !== null ? this.guidesApi.repository(params.ref, params.client) : this.guidesApi.format(params.format, params.cls, params.client),
  });
  protected readonly guide = computed(() => valueOf(this.guideAnswer));
  /** The host the addresses name in place of the page's own, which does not serve the clients (R-EP-005, Q-EP-64020); null: the page's. */
  private readonly clientsHost = computed(() => (this.ref() ? this.setup()?.host : this.guide()?.host) ?? null);
  /** The sentence above the snippets where the clients use another host than the page's, or none the reader may be told of. */
  protected readonly hostSentence = computed(() => clientsElsewhere(this.clientsHost(), this.anonymous()));
  /** No host can be named: the page has no address, no snippet and nothing a token would open. */
  protected readonly hostUnknown = computed(() => this.clientsHost()?.name === null);
  /** The sentence in the place of the button that creates a token, where the clients' host takes none a reader creates. */
  protected readonly tokenSentence = computed(() => noTokenHere(this.clientsHost()));
  /** The sentence of the step Publish where no host takes the publish the reader may make. */
  protected readonly publishSentence = computed(() => publishNowhere(this.clientsHost()));
  /**
   * The failure of the page's reads, kept while its notice reads them again (R-UI-216): the repository, the snippets, the guide, the
   * formats. Its Retry reads each that failed, and the anchors' titles and the server's address with them, so the page that comes back
   * is the page of a fresh load (it used to read the snippets and the guide only, never the repository or the formats that had failed).
   */
  protected readonly loadFailure = failureOf([this.loaded, this.setupAnswer, this.guideAnswer, this.formats], {
    also: [this.anchorTitles, this.mainBase],
  });
  /**
   * A repository of a format without clients has nothing to set up; the guide of a class asks for a format with a guide and one of
   * its classes.
   */
  protected readonly unknownGuide = computed(() => {
    if (!this.formats.hasValue()) return false;
    if (this.ref() !== null) return this.repository() !== undefined && this.descriptor() === null;
    return this.descriptor() === null || this.activeClass() === null;
  });

  /**
   * The address of the header: the repository's on this installation or the Bastion, `<project>/<repository>` for a class. Terraform,
   * OpenTofu and Ollama read a registry only at the root of a host, so such a repository's address on this installation is the host the
   * endpoint binds to it, as a module address or a model's name starts with it (formats/terraform.md R-TF-013, formats/ollama.md
   * R-OLL-019); without one, its address by path.
   */
  protected readonly addresses = computed<readonly string[]>(() => {
    const host = HOST_ROOT_FORMATS.has(this.formatName() ?? '') && !this.activeBastion() ? this.repository()?.boundHost : undefined;
    if (host) return [host];
    const url = this.ref() ? this.setup()?.registryUrl : this.guide()?.registryUrl;
    return url ? [url] : [];
  });

  // The token of the page: one pasted into More options (written into the snippets), or one created in place (shown once).
  protected readonly pasted = signal('');
  protected readonly reveal = signal(false);
  protected readonly pasteShape = computed<TokenShape | null>(() =>
    this.pasted() === '' ? null : checkTokenShape(this.pasted()),
  );
  private readonly pastedToken = computed(() => (this.pasteShape() === 'ok' ? this.pasted().trim() : null));
  protected readonly createdToken = signal<string | null>(null);
  protected readonly withPublish = signal(false);
  /** The created token may publish: where the reader ticks it, and always for ovsx, whose reads send none. */
  protected readonly tokenPublishes = computed(() => this.withPublish() || this.vsxPublishes());
  protected readonly creating = signal(false);
  protected readonly createFailure = signal<ApiError | null>(null);
  private idempotencyKey = newIdempotencyKey();
  private generation = 0;

  /** The snippets the reader copies: the client setup's for a repository, the guide's for a class. */
  protected readonly snippets = computed<readonly ClientSnippet[]>(() => {
    if (!this.ref()) return this.guide()?.snippets ?? [];
    const s = this.setup();
    if (!s) return [];
    const token = this.mode() === 'paste' && !this.anonymous() ? this.pastedToken() : null;
    return s.snippets.map((x) => fillSnippet(x, token));
  });
  /** What the page says about a snippet (Q-UI-804): its sentence, the fold of a second way, whether it needs a credential. */
  protected textOf(sn: ClientSnippet): SnippetText | null {
    return snippetText(sn.id, { anonymous: this.anonymous() });
  }
  /** The snippets of each step; one that only makes sense with a credential is not shown to an anonymous visitor (R-UI-123). */
  protected readonly byStep = computed<Record<Step, readonly ClientSnippet[]>>(() => {
    const shown = this.snippets().filter((s) => !(this.anonymous() && this.textOf(s)?.signedIn));
    return {
      configure: shown.filter((s) => s.tab === 'configure'),
      install: shown.filter((s) => s.tab === 'install'),
      publish: shown.filter((s) => s.tab === 'publish'),
      verify: shown.filter((s) => s.tab === 'verify'),
    };
  });
  protected readonly needsToken = computed(() => !this.anonymous() && this.mode() === 'paste' && this.pastedToken() === null);
  /** Where a publish goes; none where no host takes it. */
  protected readonly publishTarget = computed(() => (this.publishSentence() === null ? (this.setup()?.publishTarget ?? null) : null));
  protected readonly canReadConfig = computed(() => this.session.has('repositories:read-config'));
  /**
   * Publish is a step for who may publish (R-UI-123): the answer holds publish snippets only then (R-API-030). A virtual
   * repository without a deployment target keeps the step, with the reason, for who can read its configuration and so change it; an
   * editor of VS Code extensions publishes nothing, so there only ovsx keeps it (R-VSX-034).
   */
  protected readonly offerPublish = computed(
    () =>
      this.byStep().publish.length > 0 ||
      this.publishSentence() !== null ||
      (this.setup()?.publishTarget === null && this.ref() !== null && this.activeClass() === 'virtual' && !(this.vsx() && this.activeClient() !== 'ovsx') && this.canReadConfig() && this.activeBastion() === null),
  );
  protected readonly settingsLink = computed(() => {
    const link = this.repositoryLink();
    return link ? [...link, 'settings'] : null;
  });

  constructor() {
    // A token belongs to one repository and one client: another one drops what the page holds.
    effect(() => {
      this.ref();
      this.activeClient();
      untracked(() => this.forgetTokens());
    });
    // Going back to the variable drops a pasted token.
    effect(() => {
      if (this.mode() === 'env') untracked(() => this.pasted.set(''));
    });
    // A client whose token is read from the environment only takes no pasted one.
    effect(() => {
      if (!this.offerMore()) untracked(() => this.mode.set('env'));
    });
    inject(DestroyRef).onDestroy(() => this.forgetTokens());
  }

  protected pickClient(client: string): void {
    void this.router.navigate([], { queryParams: { client }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /** A folder the reader typed or picked: one a snippet can name goes into the query, any other is said under the field. */
  protected pickFolder(value: string): void {
    const folder = trimSlashes(value.trim());
    const ok = folder === '' || folderShape(folder);
    this.folderError.set(!ok);
    if (ok) void this.router.navigate([], { queryParams: { folder: folder || null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /** The select's value is the index of a Bastion's deployment in `targets`, or empty for this installation. */
  protected pickTarget(value: string): void {
    const d = value === '' ? null : (this.targets()[Number(value)] ?? null);
    void this.router.navigate([], {
      queryParams: { bastion: d?.bastion ?? null, address: d?.address || null },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  /** The sentence under a snippet that is for a Bastion and holds what only a Bastion needs (R-BAS-007). */
  protected readonly bastionNote = (sn: ClientSnippet): string | null =>
    this.activeBastion() !== null && sn.content.includes('replace-registry-host=always')
      ? $localize`:@@setup.bastion.replace-host:\`replace-registry-host=always\` makes npm fetch every package from this address, also when a lockfile written against another host names that host.`
      : null;

  /**
   * Creates a personal token for this repository in place (R-UI-122): read on the repository, and read and deploy on the
   * repository that receives a publish when the reader ticks it. Its value is kept in this component only.
   */
  protected async createToken(): Promise<void> {
    const setup = this.setup();
    const repository = this.ref();
    if (!setup || !repository || this.creating()) return;
    this.creating.set(true);
    this.createFailure.set(null);
    const target = setup.publishTarget;
    const publish = this.tokenPublishes() && target !== null;
    const grants: NonNullable<NonNullable<CreateTokenRequest['scope']>['repositories']> = [
      { repositories: [repository], actions: ['read'] },
      ...(publish && target ? [{ repositories: [target], actions: ['read' as const, 'deploy' as const] }] : []),
    ];
    const request: CreateTokenRequest = {
      description: $localize`:@@setup.token.description:Client setup: ${setup.client}:client:, ${repository}:repository:, ${new Date().toISOString().slice(0, 10)}:date:`,
      ttlSeconds: setup.tokenTtlSeconds,
      scope: { repositories: grants },
      selfRotatable: false,
    };
    // forgetTokens() counts a generation: an answer that arrives after the repository or the client changed belongs to a
    // setup the page no longer shows (R-UI-042, R-UI-043).
    const generation = this.generation;
    try {
      const made = await this.createOnce(request);
      if (generation !== this.generation) {
        // Nobody can copy this token any more: it must not stay alive.
        await this.tokens.revoke(made.id).catch(() => undefined);
        return;
      }
      this.createdToken.set(made.token);
    } catch (e) {
      if (generation === this.generation) this.createFailure.set(asApiError(e));
    } finally {
      this.creating.set(false);
    }
  }

  private async createOnce(request: CreateTokenRequest) {
    try {
      return await this.tokens.create(request, this.idempotencyKey);
    } catch (e) {
      // The first attempt created a token whose value was lost with its answer: revoke it and create again under a new key,
      // so that exactly one working token exists (R-UI-042).
      const lost = e instanceof ApiError && e.code === 'token_already_issued' ? e.problem?.['tokenId'] : null;
      if (typeof lost !== 'string') throw e;
      await this.tokens.revoke(lost);
      this.idempotencyKey = newIdempotencyKey();
      return this.tokens.create(request, this.idempotencyKey);
    }
  }

  protected forgetTokens(): void {
    this.generation++;
    this.createdToken.set(null);
    this.createFailure.set(null);
    this.pasted.set('');
    this.reveal.set(false);
    this.idempotencyKey = newIdempotencyKey();
  }
}
