import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, input, output } from '@angular/core';
import { FieldProblem } from '../../../api/problem';
import { fieldMessage, problemsAt } from '../../../shared/field-errors';
import { GrowArea } from '../../../shared/ui/grow-area';
import { controlIdOf } from '../settings-schema';
import { SourceSecret, UpstreamHost, UpstreamSources } from '../upstream-model';

/** The pointer of remote.sources; a field error below it opens Upstream details (R-UI-083). */
export const SOURCES_POINTER = '/remote/sources';

type SecretName = 'sshKey' | 's3Secret' | 'gcsKey';

const SECRET_POINTERS: Readonly<Record<SecretName, string>> = {
  sshKey: '/remote/sources/ssh/privateKey',
  s3Secret: '/remote/sources/s3/secretAccessKey',
  gcsKey: '/remote/sources/gcs/serviceAccountKey',
};

/** The allow-list of a source key (Q-TF-22290): its member of the form, its pointer, and its words. */
interface AllowList {
  readonly member: 'sshRepositories' | 's3Buckets' | 'gcsBuckets';
  readonly pointer: string;
  readonly label: string;
  readonly hint: string;
}

/** A well-known host of module sources: its name, as the product calls itself, and the further hosts a fetch from it goes to. */
export interface SourceHostChoice {
  readonly name: string;
  readonly hosts: readonly string[];
}

/**
 * The well-known hosts of module sources (formats/terraform.md R-TF-017, Q-TF-119): exactly the hosts Quader fetches each source form
 * from, as the matcher of internal/formats/terraform/module_sources.go writes the address. GitHub's archive comes from codeload.github.com
 * and its Git from github.com; GitLab's and Bitbucket's archives, their Git over HTTPS and their SSH addresses rewritten to HTTPS from
 * their own host; an S3 object from <bucket>.s3.<region>.<partition> or, for a bucket with a dot, s3.<region>.<partition>, the
 * partition amazonaws.com or amazonaws.com.cn; a GCS object over the JSON API of www.googleapis.com, which go-getter's detector writes,
 * or storage.googleapis.com.
 */
export const SOURCE_HOSTS: readonly SourceHostChoice[] = [
  { name: 'GitHub', hosts: ['github.com', 'codeload.github.com'] },
  { name: 'GitLab', hosts: ['gitlab.com'] },
  { name: 'Bitbucket', hosts: ['bitbucket.org'] },
  { name: 'Amazon S3', hosts: ['*.s3.*.amazonaws.com', 's3.*.amazonaws.com'] },
  { name: 'Amazon S3 China', hosts: ['*.s3.*.amazonaws.com.cn', 's3.*.amazonaws.com.cn'] },
  { name: 'Google Cloud Storage', hosts: ['www.googleapis.com', 'storage.googleapis.com'] },
];

const hostKey = (pattern: string): string => pattern.trim().toLowerCase();

/** Whether every host of the choice is a further host already. */
export function sourceHostsAdded(hosts: readonly UpstreamHost[], choice: SourceHostChoice): boolean {
  const have = new Set(hosts.map((h) => hostKey(h.pattern)));
  return choice.hosts.every((h) => have.has(h));
}

/** The further hosts with the choice's hosts that are not there yet after them, none receiving the credential; a host is never twice. */
export function withSourceHosts(hosts: readonly UpstreamHost[], choice: SourceHostChoice): readonly UpstreamHost[] {
  const have = new Set(hosts.map((h) => hostKey(h.pattern)));
  const added = choice.hosts.filter((h) => !have.has(h)).map((pattern) => ({ pattern, sendCredentials: false }));
  return added.length === 0 ? hosts : [...hosts, ...added];
}

/**
 * The well-known hosts of module sources as one-click further hosts (formats/terraform.md R-TF-017, Q-TF-119), under the further hosts
 * of a remote whose format fetches module sources: a click adds the hosts of that source that are not listed yet; a source whose hosts
 * are all listed stays in its place, marked as added, and adds nothing.
 */
@Component({
  selector: 'quader-source-hosts',
  template: `
    <div class="source-hosts" role="group" aria-labelledby="upstream-source-hosts-label">
      <span id="upstream-source-hosts-label" class="field-label" i18n="@@upstream.source-hosts">Well-known module sources</span>
      <div class="choices">
        @for (c of choices; track c.name) {
          @let added = isAdded(c);
          <button
            class="btn btn-default btn-sm"
            type="button"
            translate="no"
            [attr.aria-disabled]="added ? 'true' : null"
            [attr.title]="added ? addedTitle : null"
            (click)="add(c)"
          >
            @if (added) {
              <span class="material-icons" aria-hidden="true">check</span>
            }
            {{ c.name }}
          </button>
        }
      </div>
      <p class="hint" i18n="@@upstream.source-hosts.hint">Adds the hosts a module's download may name for that source.</p>
    </div>
  `,
  styles: `
    .source-hosts {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-start: var(--quader-space-2);
    }
    .choices {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .hint {
      margin: 0;
    }
  `,
})
export class SourceHosts {
  /** The further hosts of the form as it shows them. */
  readonly hosts = input.required<readonly UpstreamHost[]>();
  /** A source whose hosts are not all listed was clicked: the form adds them to its current hosts (withSourceHosts). */
  readonly chosen = output<SourceHostChoice>();

  protected readonly choices = SOURCE_HOSTS;
  protected readonly addedTitle = $localize`:@@upstream.source-hosts.added:Added`;

  protected isAdded(choice: SourceHostChoice): boolean {
    return sourceHostsAdded(this.hosts(), choice);
  }

  protected add(choice: SourceHostChoice): void {
    if (!this.isAdded(choice)) this.chosen.emit(choice);
  }
}

/**
 * The access of a remote to the sources its upstream's documents name on other hosts (formats/terraform.md R-TF-017, Q-TF-105 to
 * Q-TF-107), a detail of Upstream details: the SSH key with the host keys Quader pins, the S3 access key, the Google service account's
 * key. Every key is write-only, as the password is: a stored one is said to be there and is never shown, kept while nothing is typed and
 * removed on request; with another address of the remote each stored one says that it is asked for again (Q-REPO-740). Without any of
 * them a source is fetched anonymously, and an SSH host without a pinned key is not fetched. Each key has the list of what it may read
 * below it, empty for no limit (Q-TF-22290).
 */
@Component({
  selector: 'quader-source-access',
  imports: [GrowArea, NgTemplateOutlet],
  template: `
    <ng-template #allowed let-list>
      @let id = controlId(list.pointer);
      <div class="field">
        <label class="field-label" [attr.for]="id">{{ list.label }}</label>
        <textarea
          class="area-input key-input list-input"
          quaderGrow
          rows="2"
          spellcheck="false"
          autocomplete="off"
          translate="no"
          [id]="id"
          [value]="textOf(list)"
          [attr.aria-invalid]="invalid(list.pointer)"
          [attr.aria-describedby]="id + '-hint'"
          (input)="setList(list, $any($event.target).value)"
        ></textarea>
        <p class="hint" [id]="id + '-hint'">{{ list.hint }}</p>
        @for (e of problems(list.pointer); track $index) {
          <p class="field-error">{{ message(e) }}</p>
        }
      </div>
    </ng-template>
    <div class="field sources" role="group" aria-labelledby="upstream-sources-label" [id]="groupId">
      <span id="upstream-sources-label" class="field-label" i18n="@@upstream.sources">Access to module sources</span>
      <p class="hint" i18n="@@upstream.sources.hint">
        A module's download may name a source on another host: a Git repository over SSH, an S3 bucket or a Cloud Storage bucket. Quader
        fetches it with these keys and serves it from its own store; without a key a source is fetched anonymously.
      </p>

      <div class="field">
        <label class="field-label" for="f-remote-sources-ssh-privateKey" i18n="@@upstream.sources.ssh-key">SSH private key</label>
        <textarea
          id="f-remote-sources-ssh-privateKey"
          class="area-input key-input"
          rows="3"
          spellcheck="false"
          autocomplete="off"
          translate="no"
          [placeholder]="placeholder('sshKey')"
          [value]="sources().sshKey.typed"
          [attr.aria-invalid]="invalid('/remote/sources/ssh/privateKey')"
          [attr.aria-describedby]="askedAgain('sshKey') ? 'd-remote-sources-ssh-privateKey a-remote-sources-ssh-privateKey' : 'd-remote-sources-ssh-privateKey'"
          (input)="type('sshKey', $any($event.target).value)"
        ></textarea>
        <p id="d-remote-sources-ssh-privateKey" class="hint" i18n="@@upstream.sources.ssh-key.hint">
          A key without a passphrase. It is used only for the hosts below.
        </p>
        @if (askedAgain('sshKey')) {
          <p id="a-remote-sources-ssh-privateKey" class="hint" data-testid="source-key-asked">{{ askedAgainText }}</p>
        }
        @if (sources().sshKey.stored) {
          <label class="check-row" for="f-remote-sources-ssh-privateKey-clear">
            <input
              id="f-remote-sources-ssh-privateKey-clear"
              type="checkbox"
              [checked]="sources().sshKey.clear"
              (change)="clear('sshKey', $any($event.target).checked)"
            />
            <span i18n="@@upstream.sources.ssh-key.clear">Remove the stored SSH key</span>
          </label>
        }
        @for (e of problems('/remote/sources/ssh/privateKey'); track $index) {
          <p class="field-error">{{ message(e) }}</p>
        }
      </div>

      <div class="field">
        <label class="field-label" for="f-remote-sources-ssh-knownHosts" i18n="@@upstream.sources.known-hosts">SSH host keys</label>
        <textarea
          id="f-remote-sources-ssh-knownHosts"
          class="area-input key-input"
          rows="3"
          spellcheck="false"
          autocomplete="off"
          translate="no"
          [placeholder]="knownHostsPlaceholder"
          [value]="sources().knownHosts"
          [attr.aria-invalid]="invalid('/remote/sources/ssh/knownHosts')"
          aria-describedby="d-remote-sources-ssh-knownHosts"
          (input)="set({ knownHosts: $any($event.target).value })"
        ></textarea>
        <p id="d-remote-sources-ssh-knownHosts" class="hint" i18n="@@upstream.sources.known-hosts.hint">
          One line per host in the form of known_hosts, such as the output of ssh-keyscan. Quader connects only to a host listed here and
          only while it shows this key.
        </p>
        @for (e of problems('/remote/sources/ssh/knownHosts'); track $index) {
          <p class="field-error">{{ message(e) }}</p>
        }
      </div>
      <ng-container [ngTemplateOutlet]="allowed" [ngTemplateOutletContext]="{ $implicit: lists.ssh }" />

      <div class="inline-fields s3">
        <div class="field">
          <label class="field-label" for="f-remote-sources-s3-accessKeyId" i18n="@@upstream.sources.s3-id">S3 access key ID</label>
          <input
            id="f-remote-sources-s3-accessKeyId"
            class="text-input field-w-name"
            type="text"
            autocomplete="off"
            spellcheck="false"
            translate="no"
            [value]="sources().s3AccessKeyId"
            [attr.aria-invalid]="invalid('/remote/sources/s3/accessKeyId')"
            (input)="set({ s3AccessKeyId: $any($event.target).value })"
          />
          @for (e of problems('/remote/sources/s3/accessKeyId'); track $index) {
            <p class="field-error">{{ message(e) }}</p>
          }
        </div>
        <div class="field">
          <label class="field-label" for="f-remote-sources-s3-secretAccessKey" i18n="@@upstream.sources.s3-secret">S3 secret access key</label>
          <input
            id="f-remote-sources-s3-secretAccessKey"
            class="text-input field-w-name"
            type="password"
            autocomplete="new-password"
            spellcheck="false"
            [placeholder]="placeholder('s3Secret')"
            [value]="sources().s3Secret.typed"
            [attr.aria-invalid]="invalid('/remote/sources/s3/secretAccessKey')"
            [attr.aria-describedby]="askedAgain('s3Secret') ? 'a-remote-sources-s3-secretAccessKey' : null"
            (input)="type('s3Secret', $any($event.target).value)"
          />
          @if (askedAgain('s3Secret')) {
            <p id="a-remote-sources-s3-secretAccessKey" class="hint" data-testid="source-key-asked">{{ askedAgainText }}</p>
          }
          @if (sources().s3Secret.stored) {
            <label class="check-row" for="f-remote-sources-s3-secretAccessKey-clear">
              <input
                id="f-remote-sources-s3-secretAccessKey-clear"
                type="checkbox"
                [checked]="sources().s3Secret.clear"
                (change)="clear('s3Secret', $any($event.target).checked)"
              />
              <span i18n="@@upstream.sources.s3-secret.clear">Remove the stored S3 key</span>
            </label>
          }
          @for (e of problems('/remote/sources/s3/secretAccessKey'); track $index) {
            <p class="field-error">{{ message(e) }}</p>
          }
        </div>
      </div>
      <p class="hint" i18n="@@upstream.sources.s3.hint">
        Signs the requests to Amazon S3 and to the further hosts that receive the credential, such as an S3-compatible store.
      </p>
      <ng-container [ngTemplateOutlet]="allowed" [ngTemplateOutletContext]="{ $implicit: lists.s3 }" />

      <div class="field">
        <label class="field-label" for="f-remote-sources-gcs-serviceAccountKey" i18n="@@upstream.sources.gcs-key"
          >Google service account key</label
        >
        <textarea
          id="f-remote-sources-gcs-serviceAccountKey"
          class="area-input key-input"
          rows="3"
          spellcheck="false"
          autocomplete="off"
          translate="no"
          [placeholder]="placeholder('gcsKey')"
          [value]="sources().gcsKey.typed"
          [attr.aria-invalid]="invalid('/remote/sources/gcs/serviceAccountKey')"
          [attr.aria-describedby]="askedAgain('gcsKey') ? 'd-remote-sources-gcs-serviceAccountKey a-remote-sources-gcs-serviceAccountKey' : 'd-remote-sources-gcs-serviceAccountKey'"
          (input)="type('gcsKey', $any($event.target).value)"
        ></textarea>
        <p id="d-remote-sources-gcs-serviceAccountKey" class="hint" i18n="@@upstream.sources.gcs-key.hint">
          The JSON key of a service account that may read the buckets. Its tokens go to Google's storage alone.
        </p>
        @if (askedAgain('gcsKey')) {
          <p id="a-remote-sources-gcs-serviceAccountKey" class="hint" data-testid="source-key-asked">{{ askedAgainText }}</p>
        }
        @if (sources().gcsKey.stored) {
          <label class="check-row" for="f-remote-sources-gcs-serviceAccountKey-clear">
            <input
              id="f-remote-sources-gcs-serviceAccountKey-clear"
              type="checkbox"
              [checked]="sources().gcsKey.clear"
              (change)="clear('gcsKey', $any($event.target).checked)"
            />
            <span i18n="@@upstream.sources.gcs-key.clear">Remove the stored service account key</span>
          </label>
        }
        @for (e of problems('/remote/sources/gcs/serviceAccountKey'); track $index) {
          <p class="field-error">{{ message(e) }}</p>
        }
      </div>
      <ng-container [ngTemplateOutlet]="allowed" [ngTemplateOutletContext]="{ $implicit: lists.gcs }" />
      @for (e of ownProblems(); track $index) {
        <p class="field-error">{{ message(e) }}</p>
      }
    </div>
  `,
  styles: `
    /* The section's field styles are scoped to it and do not reach this component: a label above its control, as there. */
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    .sources > .field {
      margin-block-start: var(--quader-space-2);
    }
    .key-input {
      font-family: var(--quader-font-mono);
      inline-size: 100%;
      max-inline-size: 40rem;
    }
    .list-input {
      max-inline-size: 28rem;
    }
    .s3 {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-3);
      margin-block-start: var(--quader-space-2);
    }
    .s3 > .field {
      min-inline-size: 0;
      max-inline-size: 100%;
    }
  `,
})
export class SourceAccess {
  readonly sources = input.required<UpstreamSources>();
  /** The form names another address than the stored one, for which the save keeps no stored key (`addressDiffers`). */
  readonly addressDiffers = input(false);
  /** Server field problems by pointer (`ApiError.fieldErrors`). */
  readonly fieldErrors = input<ReadonlyMap<string, FieldProblem>>(new Map());
  /** A change of some members, which the section merges into the form's current remote.sources. */
  readonly sourcesChange = output<Partial<UpstreamSources>>();

  protected readonly groupId = controlIdOf(SOURCES_POINTER);
  protected readonly controlId = controlIdOf;
  protected readonly lists: Readonly<Record<'ssh' | 's3' | 'gcs', AllowList>> = {
    ssh: {
      member: 'sshRepositories',
      pointer: '/remote/sources/ssh/allowedRepositories',
      label: $localize`:@@upstream.sources.ssh-allowed:Repositories the SSH key may read`,
      hint: $localize`:@@upstream.sources.ssh-allowed.hint:One per line: a host, a folder or a repository, such as git.example.com/platform, with everything below it. Any other repository is refused. Empty: every repository the key can read.`,
    },
    s3: {
      member: 's3Buckets',
      pointer: '/remote/sources/s3/allowedBuckets',
      label: $localize`:@@upstream.sources.s3-allowed:Buckets the S3 key may read`,
      hint: $localize`:@@upstream.sources.s3-allowed.hint:One per line: a bucket or a folder in it, such as acme-modules/network, with everything below it. Anything else is fetched without the key. Empty: every bucket the key can read.`,
    },
    gcs: {
      member: 'gcsBuckets',
      pointer: '/remote/sources/gcs/allowedBuckets',
      label: $localize`:@@upstream.sources.gcs-allowed:Buckets the service account may read`,
      hint: $localize`:@@upstream.sources.gcs-allowed.hint:One per line: a bucket or a folder in it, such as acme-modules/network, with everything below it. Anything else is fetched without the key. Empty: every bucket the account can read.`,
    },
  };
  private readonly storedPlaceholder = $localize`:@@upstream.sources.stored:Stored. Leave empty to keep it.`;
  protected readonly askedAgainText = $localize`:@@upstream.sources.address-changed:The address differs from the stored one, so the stored key is not kept for it: type it again to save, or remove it.`;
  protected readonly knownHostsPlaceholder = 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA…';

  /** A problem at remote.sources itself (a format without it answers not_applicable there). */
  protected readonly ownProblems = computed(() => [...this.fieldErrors().entries()].filter(([p]) => p === SOURCES_POINTER).map(([, e]) => e));

  /** The save would not keep the stored key: the hint stays while it is typed or removed, so that nothing below it moves. */
  protected askedAgain(name: SecretName): boolean {
    return this.sources()[name].stored && this.addressDiffers();
  }

  /** Says that an empty field keeps the stored key, only while that is so: not for another address, and not once the server refused it. */
  protected placeholder(name: SecretName): string {
    const s = this.sources()[name];
    const kept = s.stored && !s.clear && !this.addressDiffers() && this.problems(SECRET_POINTERS[name]).length === 0;
    return kept ? this.storedPlaceholder : '';
  }

  protected set(change: Partial<UpstreamSources>): void {
    this.sourcesChange.emit(change);
  }

  protected textOf(list: AllowList): string {
    return this.sources()[list.member];
  }

  protected setList(list: AllowList, text: string): void {
    this.set({ [list.member]: text });
  }

  protected type(name: SecretName, typed: string): void {
    const s: SourceSecret = this.sources()[name];
    this.set({ [name]: { ...s, typed } });
  }

  protected clear(name: SecretName, clear: boolean): void {
    const s: SourceSecret = this.sources()[name];
    this.set({ [name]: { ...s, clear, typed: clear ? '' : s.typed } });
  }

  protected problems(pointer: string): readonly FieldProblem[] {
    return problemsAt(this.fieldErrors(), pointer);
  }

  protected invalid(pointer: string): 'true' | null {
    return this.problems(pointer).length > 0 ? 'true' : null;
  }

  protected message(problem: FieldProblem): string {
    return fieldMessage(problem);
  }
}
