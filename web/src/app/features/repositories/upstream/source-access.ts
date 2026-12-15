import { Component, computed, input, output } from '@angular/core';
import { FieldProblem } from '../../../api/problem';
import { fieldMessage, problemsAt } from '../../../shared/field-errors';
import { controlIdOf } from '../settings-schema';
import { SourceSecret, UpstreamSources } from '../upstream-model';

/** The pointer of remote.sources; a field error below it opens Upstream details (R-UI-083). */
export const SOURCES_POINTER = '/remote/sources';

type SecretName = 'sshKey' | 's3Secret' | 'gcsKey';

/**
 * The access of a remote to the sources its upstream's documents name on other hosts (formats/terraform.md R-TF-017, Q-TF-105 to
 * Q-TF-107), a detail of Upstream details: the SSH key with the host keys Quader pins, the S3 access key, the Google service account's
 * key. Every key is write-only, as the password is: a stored one is said to be there and is never shown, kept while nothing is typed and
 * removed on request. Without any of them a source is fetched anonymously, and an SSH host without a pinned key is not fetched.
 */
@Component({
  selector: 'quader-source-access',
  template: `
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
          [placeholder]="sources().sshKey.stored && !sources().sshKey.clear ? storedPlaceholder : ''"
          [value]="sources().sshKey.typed"
          [attr.aria-invalid]="invalid('/remote/sources/ssh/privateKey')"
          aria-describedby="d-remote-sources-ssh-privateKey"
          (input)="type('sshKey', $any($event.target).value)"
        ></textarea>
        <p id="d-remote-sources-ssh-privateKey" class="hint" i18n="@@upstream.sources.ssh-key.hint">
          A key without a passphrase. It is used only for the hosts below.
        </p>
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
            [placeholder]="sources().s3Secret.stored && !sources().s3Secret.clear ? storedPlaceholder : ''"
            [value]="sources().s3Secret.typed"
            [attr.aria-invalid]="invalid('/remote/sources/s3/secretAccessKey')"
            (input)="type('s3Secret', $any($event.target).value)"
          />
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
          [placeholder]="sources().gcsKey.stored && !sources().gcsKey.clear ? storedPlaceholder : ''"
          [value]="sources().gcsKey.typed"
          [attr.aria-invalid]="invalid('/remote/sources/gcs/serviceAccountKey')"
          aria-describedby="d-remote-sources-gcs-serviceAccountKey"
          (input)="type('gcsKey', $any($event.target).value)"
        ></textarea>
        <p id="d-remote-sources-gcs-serviceAccountKey" class="hint" i18n="@@upstream.sources.gcs-key.hint">
          The JSON key of a service account that may read the buckets. Its tokens go to Google's storage alone.
        </p>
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
  /** Server field problems by pointer (`ApiError.fieldErrors`). */
  readonly fieldErrors = input<ReadonlyMap<string, FieldProblem>>(new Map());
  /** A change of some members, which the section merges into the form's current remote.sources. */
  readonly sourcesChange = output<Partial<UpstreamSources>>();

  protected readonly groupId = controlIdOf(SOURCES_POINTER);
  protected readonly storedPlaceholder = $localize`:@@upstream.sources.stored:Stored. Leave empty to keep it.`;
  protected readonly knownHostsPlaceholder = 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA…';

  /** A problem at remote.sources itself (a format without it answers not_applicable there). */
  protected readonly ownProblems = computed(() => [...this.fieldErrors().entries()].filter(([p]) => p === SOURCES_POINTER).map(([, e]) => e));

  protected set(change: Partial<UpstreamSources>): void {
    this.sourcesChange.emit(change);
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
