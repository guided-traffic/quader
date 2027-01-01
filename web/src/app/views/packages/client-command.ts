import { Component, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { AddressField } from '../../shared/address-field';
import { CodeWindow } from '../../shared/code/code-window';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Skeleton } from '../../shared/ui/skeleton';
import type { ClientSetupQuery, ClientSnippet } from '../../api/packages-api';
import { CommandReads } from './command-reads';
import { installFormLabel } from '../../features/setup/clients';
import { Destination } from './destinations';
import { Sentence } from '../../shared/sentence';
import { clientsElsewhere, publishNowhere } from '../setup/clients-elsewhere';

/** What one command of a panel asks `client-setup` (R-API-030): the panel's command and its button's read ahead ask the same. */
export interface CommandRead {
  readonly repository: string;
  readonly query: ClientSetupQuery;
}

/** The facts a command is asked by; see the inputs of `ClientCommand`. */
export interface CommandFacts {
  readonly repository: string | null;
  readonly client: string | null;
  readonly destination: Destination | null;
  readonly path: string | null;
  readonly sha256: string | null;
  readonly digest: string | null;
  readonly version: string | null;
  readonly kind: string | null;
  readonly name: string;
}

/**
 * The read of one command (`credentials=none`, R-API-030): a file's download or upload by its path, else the package's install by its
 * name, its version (none for a pull by digest, whose digest follows the reference) and its kind; on a Bastion's deployment with
 * `bastion` and `address`. Undefined while the repository, the client or the version is not known.
 */
export function commandRead(f: CommandFacts): CommandRead | undefined {
  if (!f.repository || !f.client) return undefined;
  const d = f.destination;
  const at = d ? { bastion: d.bastion, ...(d.address ? { address: d.address } : {}) } : {};
  if (f.path !== null) {
    return { repository: f.repository, query: { client: f.client, credentials: 'none', path: f.path, ...(f.sha256 ? { sha256: f.sha256 } : {}), ...at } };
  }
  const version = f.digest ? '' : f.version;
  if (version === null) return undefined;
  return {
    repository: f.repository,
    query: {
      client: f.client,
      credentials: 'none',
      package: f.name,
      ...(version !== '' ? { version } : {}),
      ...(f.kind ? { kind: f.kind } : {}),
      ...at,
    },
  };
}

/**
 * A command the page writes itself instead of reading it (`content` of `ClientCommand`): its text, and for several lines the language and
 * the file name of the snippet's window.
 */
export interface WrittenCommand {
  readonly text: string;
  readonly language: ClientSnippet['language'];
  readonly fileName: string | null;
}

/** A command longer than this many lines is collapsed behind an expander (R-UI-009). */
export const COLLAPSE_AFTER_LINES = 3;

/**
 * The install command of one version in one repository for one client (R-UI-009): the install snippet of the client setup answer
 * (R-API-030) for that client, with the package and the version filled in and quoted by the server. It asks with
 * `credentials=none`, so it never holds a token. A command of one line is one copyable field (Q-UI-320), a longer one the snippet's
 * window (Q-UI-801), collapsed after three lines. With a `digest` (an image's, formats/oci.md R-OCI-041) it is the pull by digest: the
 * command of the image without its tag, and `@<digest>` after the reference, which ends the command's line (the digest is `sha256:` and
 * hex digits, nothing a shell reads). The panel of a version's commands (`<quader-client-command-menu>`, Q-UI-1066, Q-UI-1240), in a
 * repository's list and in the head of a version's page, shows it once per client of the format, a tab each, and an image's pull by
 * digest as the second line of the tab. With a `path` (a generic repository's file or folder, formats/generic.md R-GENERIC-017) it asks
 * for that path instead of a package: the file's download, the check of it by `snippetId`, or the upload into a folder by `tab`.
 * A client whose answer holds several install snippets has several forms of installing the
 * package (NuGet's `dotnet add package`, Paket, a script's directive, a file-based app, Cake; Visual Studio's PackageReference, Package
 * Manager console and Central Package Management, formats/nuget.md R-NUGET-037, Q-UI-1360): a select **Form** above the command picks
 * one, the server's first by default and kept while the panel stands; a client with one form shows no select. The version's `kind` (a
 * .NET tool, a template) asks for the forms of its kind. With a `destination`, a Bastion's deployment that distributes the repository
 * (Q-UI-1657), the command is the server's on that deployment's address.
 */
@Component({
  selector: 'quader-client-command',
  imports: [AddressField, CodeWindow, ErrorNotice, Sentence, Skeleton],
  template: `
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (waiting()) {
      <!-- In a popover the command loads in its final size (R-UI-217's exception): a bar of a one-line command's field, the panel's
           width, which a screen reader hears as the sentence of what loads. -->
      <div class="command-waiting" aria-busy="true">
        <quader-skeleton i18n="@@pkg.install.loading">Loading the command.</quader-skeleton>
      </div>
    } @else if (command()) {
      @if (forms().length > 1) {
        <!-- Several forms of installing the package: one is shown, the select picks it (Q-UI-1360). -->
        <label class="command-form">
          <span i18n="@@pkg.install.form">Form</span>
          <select class="select-input" (change)="pickForm($event)">
            @for (f of forms(); track f.id) {
              <option [value]="f.id" [selected]="f.id === snippet()?.id">{{ f.label }}</option>
            }
          </select>
        </label>
      }
      @if (oneLine()) {
        <!-- A one-line command is one copyable value, as an address is: the field with its joined copy button (Q-UI-320). -->
        <quader-address-field
          class="command-field"
          [style.--command-chars]="command().length"
          [value]="command()"
          [label]="commandLabel()"
          [copyLabel]="copyLabel()"
        />
      } @else {
        <!-- A command of several lines is the window of Set up client, one look for a snippet everywhere (Q-UI-801). -->
        @if (snippet(); as sn) {
          <quader-code-window
            [content]="command()"
            [language]="sn.language"
            [fileName]="sn.fileName"
            [marks]="sn.marks"
            [copyLabel]="copyLabel()"
            [downloadable]="false"
            [shownLines]="shownLines()"
          />
        }
      }
      @if (collapsible()) {
        <button
          type="button"
          class="btn btn-tertiary expander"
          [attr.aria-expanded]="expanded()"
          (click)="expanded.set(!expanded())"
        >
          @if (expanded()) {
            <ng-container i18n="@@pkg.install.collapse">Show less</ng-container>
          } @else {
            <ng-container i18n="@@pkg.install.expand">Show the whole command</ng-container>
          }
        </button>
      }
    }
    @if (hostSentence(); as sentence) {
      <p class="command-host" data-testid="command-host"><quader-sentence [text]="sentence" /></p>
    }
  `,
  styleUrl: './client-command.scss',
  host: { class: 'client-command', '[class.with-sentence]': 'hostSentence() !== null' },
})
export class ClientCommand {
  private readonly commands = inject(CommandReads);

  readonly format = input.required<string>();
  readonly name = input('');
  /** The version string; null while none is selected. */
  readonly version = input<string | null>(null);
  /** The qualified name of the repository the command installs through; null while none is chosen. */
  readonly repository = input<string | null>(null);
  /** The client of R-API-030 (`npm`, `podman`, …); null while none is chosen. */
  readonly client = input<string | null>(null);
  /**
   * A command the page writes itself instead of the server's (freshclam's lines on the admin page of `upstream/clamav`, built from the
   * item's address, Q-UI-909): shown as a read command is, one line a field and several the snippet's window, each with one copy button,
   * the window whole as on Set up client; nothing is read, and the inputs that ask for a command are not needed.
   */
  readonly content = input<WrittenCommand | null>(null);
  /** An image's digest: the command pulls the image by it instead of by the tag. */
  readonly digest = input<string | null>(null);
  /**
   * A file's path, or a folder's with a trailing slash, of a generic repository (formats/generic.md R-GENERIC-017): the command is the
   * server's for that path instead of a package's, the address and the name filled in and quoted by it.
   */
  readonly path = input<string | null>(null);
  /** The file's SHA-256, which the server writes into the check of a download. */
  readonly sha256 = input<string | null>(null);
  /** The tab of the client setup whose first snippet is the command: `install`, or `publish` for an upload into a folder. */
  readonly tab = input<'install' | 'publish'>('install');
  /** A snippet by its id instead of the tab's first: the check of a download (`curl.install.checksum`). */
  readonly snippetId = input<string | null>(null);
  /**
   * The version's kind, as its metadata names it (NuGet's `dotnet-tool`, `template`, `msbuild-sdk`, `powershell-module`,
   * `powershell-script`, `chocolatey`): the server's forms of that kind.
   */
  readonly kind = input<string | null>(null);
  /**
   * A Bastion's deployment the command installs from (R-BAS-007, Q-UI-1657): the server's command on that address (`bastion` and
   * `address` of `client-setup`); null: this installation.
   */
  readonly destination = input<Destination | null>(null);
  /** The command holds no address (Cargo's `cargo publish --registry <name>`): the host the clients use is said under it. */
  readonly namesHost = input(false);
  /** What the command is asked by is still read (a list's row's version, R-UI-269): the bar stands where the command will. */
  readonly pending = input(false);
  /** The accessible name of the one-line field; the menu names the client in it. */
  readonly commandLabel = input($localize`:@@pkg.install.command:Install command`);
  /** The accessible name and title of the copy button. */
  readonly copyLabel = input($localize`:@@pkg.install.copy:Copy install command`);

  protected readonly expanded = signal(false);
  /** The form picked in the select; null is the server's first. */
  private readonly picked = signal<string | null>(null);

  /** The repository and the query of the command's read; undefined while there is nothing to ask. */
  private readonly read = computed(
    () =>
      this.content() ? undefined : commandRead({
        repository: this.repository(),
        client: this.client(),
        destination: this.destination(),
        path: this.path(),
        sha256: this.sha256(),
        digest: this.digest(),
        version: this.version(),
        kind: this.kind(),
        name: this.name(),
      }),
    { equal: (a, b) => a?.repository === b?.repository && JSON.stringify(a?.query) === JSON.stringify(b?.query) },
  );

  /** The command's read, through the page's reads of the panels' commands (`CommandReads`): one read per command and page. */
  protected readonly answer = resource({
    params: () => this.read(),
    loader: ({ params }) => this.commands.get(params.repository, params.query),
  });
  /**
   * The answer shown: the read's, or the page's last answer for the same command while the read runs, so that a panel whose button read
   * its commands ahead opens with them (R-UI-217's exception).
   */
  private readonly shown = computed(() => {
    const read = this.read();
    return valueOf(this.answer) ?? (read ? this.commands.peek(read.repository, read.query) : null);
  });
  /** The command loads and nothing of it is known yet: the panel shows its skeleton bar where the command will stand. */
  protected readonly waiting = computed(() => this.pending() || (this.shown() === null && this.answer.isLoading()));

  /**
   * The forms of the tab's command, in the server's order (R-NUGET-037): the tab's first snippet, and every further one the page names as
   * a form (`installFormLabel`); a snippet without a name (Ansible's requirements file, a file's check) stays on Set up client or its own
   * line.
   */
  private readonly installs = computed(() =>
    (this.shown()?.snippets.filter((s) => s.tab === this.tab()) ?? []).filter((s, i) => i === 0 || installFormLabel(s.id) !== null),
  );
  protected readonly forms = computed(() => (this.snippetId() ? [] : this.installs().map((s) => ({ id: s.id, label: installFormLabel(s.id) ?? s.id }))));
  protected readonly snippet = computed<ClientSnippet | null>(() => {
    const written = this.content();
    if (written) return { id: 'written', tab: this.tab(), language: written.language, fileName: written.fileName, partOfFile: written.fileName !== null, content: written.text, marks: [] };
    const id = this.snippetId();
    if (id) return this.shown()?.snippets.find((s) => s.id === id) ?? null;
    const all = this.installs();
    return all.find((s) => s.id === this.picked()) ?? all[0] ?? null;
  });
  protected readonly command = computed(() => {
    const text = this.snippet()?.content.trimEnd() ?? '';
    const digest = this.digest();
    return digest && text !== '' && !text.includes('\n') ? `${text}@${digest}` : text;
  });
  protected readonly lines = computed(() => this.command().split('\n'));
  /** A command of more than three lines folds; a written one is setup material, whole as on Set up client (Q-UI-801). */
  protected readonly collapsible = computed(() => this.content() === null && this.lines().length > COLLAPSE_AFTER_LINES);
  /**
   * How many lines the command shows folded; null for all of them, at whatever height they wrap to, so a long line never scrolls
   * inside the window (R-UI-215). The height follows it with the animation of the style guide.
   */
  protected readonly shownLines = computed(() => (this.collapsible() && !this.expanded() ? COLLAPSE_AFTER_LINES : null));
  /**
   * What stands in the place of a command no host takes or none can be named for (R-EP-005, Q-EP-64020); and under a command that names
   * no address itself (`namesHost`), the host its client uses where that is not the page's.
   */
  protected readonly hostSentence = computed(() => {
    if (this.waiting() || this.failure()) return null;
    const setup = this.shown();
    const host = setup?.host;
    if (this.tab() === 'publish' && host?.publishLeftOut) return publishNowhere(host);
    return host?.name === null || this.namesHost() ? clientsElsewhere(host, setup?.username === null) : null;
  });
  /** The command's failure, kept while its notice reads it again (R-UI-216). */
  protected readonly failure = failureOf(this.answer);
  /** A command of one line is shown as one copyable field (Q-UI-320); a longer one is the snippet's window (Q-UI-801). */
  protected readonly oneLine = computed(() => !this.command().includes('\n'));

  constructor() {
    // Another version or another package starts collapsed again.
    effect(() => {
      this.version();
      untracked(() => this.expanded.set(false));
    });
  }

  protected pickForm(event: Event): void {
    this.picked.set((event.target as HTMLSelectElement).value);
    this.expanded.set(false);
  }
}
