import { Component, Injectable, LOCALE_ID, computed, inject, input, signal } from '@angular/core';
import type { Schema } from '../api/types';

/**
 * Where a package's first version in a local repository stands in front of the one a remote repository serves (R-REPO-048,
 * Q-REPO-219780): a copy says it in a version's note, an upload in the header `Quader-Shadows` of its answer, a restore in its answer. The server names a virtual
 * repository only where the caller reads it, and its remote member only where they read that one too.
 */
export type InFront = Schema<'InFront'>;

/** The header of an upload's answer that carries an `InFront`. */
export const IN_FRONT_HEADER = 'Quader-Shadows';

const NAME = '"([^"\\\\]*)"';

/** The header's value, a dictionary of RFC 8941: `repository="web/local", claimed, in=("web/all";remote="web/remote"), more`; null for no such value. */
export function parseInFront(header: string | null): InFront | null {
  const whole = new RegExp(`^repository=${NAME}(, claimed)?, in=\\(([^)]*)\\)(, more)?$`).exec(header ?? '');
  if (!whole) return null;
  const pairs = [...whole[3]!.matchAll(new RegExp(`${NAME}(?:;remote=${NAME})?`, 'g'))].map((p) => ({
    virtual: p[1]!,
    ...(p[2] === undefined ? {} : { remote: p[2] }),
  }));
  return { repository: whole[1]!, claimed: !!whole[2], pairs, more: !!whole[4] };
}

/**
 * The sentence, with the way back. A repository that claims the name takes the package over in its virtual repositories, and only the API
 * removes that claim; one that claims nothing comes first in them.
 */
export function inFrontText(f: InFront, locale: string): string {
  const list = (names: readonly string[]) => new Intl.ListFormat(locale, { type: 'conjunction' }).format(new Set(names));
  const virtuals = f.pairs.map((p) => p.virtual);
  const where = f.more ? $localize`:@@in-front.more:${[...new Set(virtuals)].join(', ')}:repositories: and more` : list(virtuals);
  // One remote repository the reader does not see leaves all of them unnamed: the sentence would name the wrong one for its virtual one.
  const remotes = f.more ? [] : f.pairs.flatMap((p) => p.remote ?? []);
  const from = remotes.length > 0 && remotes.length === f.pairs.length ? list(remotes) : null;
  const local = f.repository;
  if (f.claimed) {
    const said =
      f.pairs.length === 0
        ? $localize`:@@in-front.claimed-unnamed:With this version the package comes from ${local}:local: in virtual repositories you cannot open, no longer from a remote repository.`
        : from === null
          ? $localize`:@@in-front.claimed-remote-unnamed:With this version the package comes from ${local}:local: in ${where}:virtual:, no longer from a remote repository.`
          : $localize`:@@in-front.claimed:With this version the package comes from ${local}:local: in ${where}:virtual:, no longer from ${from}:remote:.`;
    return `${said} ${$localize`:@@in-front.undo-claimed:To undo it, delete the version and remove the claim of its name through the API.`}`;
  }
  const said =
    f.pairs.length === 0
      ? $localize`:@@in-front.first-unnamed:With this version the package comes from ${local}:local: first in virtual repositories you cannot open, before a remote repository.`
      : from === null
        ? $localize`:@@in-front.first-remote-unnamed:With this version the package comes from ${local}:local: first in ${where}:virtual:, before a remote repository.`
        : $localize`:@@in-front.first:With this version the package comes from ${local}:local: first in ${where}:virtual:, before ${from}:remote:.`;
  return `${said} ${$localize`:@@in-front.undo:To undo it, delete the version.`}`;
}

/** What the answers of an upload dialog's transfers said, for its notice: the one client that sends files tells it, the notice reads it. */
@Injectable({ providedIn: 'root' })
export class UploadsInFront {
  private readonly told = signal<readonly string[]>([]);
  readonly all = computed(() => this.told().flatMap((h) => parseInFront(h) ?? []));

  clear(): void {
    this.told.set([]);
  }

  /** The header of an answer, null for none; what was told already is not told again. */
  tell(header: string | null): void {
    if (header !== null) this.told.update((t) => (t.includes(header) ? t : [...t, header]));
  }
}

/** The notice of an act that put packages in front of a remote repository's: a line for each `InFront` an answer carried. */
@Component({
  selector: 'quader-in-front',
  template: `
    @for (line of lines(); track line) {
      <p class="banner-warning" role="status" data-testid="in-front">
        <span class="material-icons" aria-hidden="true">info</span>
        <span class="said">
          @if (name()) {
            <strong translate="no">{{ name() }}</strong>&ngsp;
          }
          <span>{{ line }}</span>
        </span>
      </p>
    }
  `,
  styles: `
    .said {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    strong {
      display: block;
    }
    .material-icons {
      flex: none;
    }
  `,
})
export class InFrontNotice {
  private readonly locale = inject(LOCALE_ID);

  readonly of = input.required<readonly InFront[]>();
  /** What the act was about, where the notice outlives its row: a restored version's name. */
  readonly name = input('');

  protected readonly lines = computed(() => this.of().map((f) => inFrontText(f, this.locale)));
}

/** The notice of an upload dialog, for every format alike: a line for each package the dialog's uploads put in front of a remote repository's. */
@Component({
  selector: 'quader-uploads-in-front',
  imports: [InFrontNotice],
  template: `<quader-in-front [of]="uploads.all()" />`,
})
export class UploadsInFrontNotice {
  protected readonly uploads = inject(UploadsInFront);

  constructor() {
    this.uploads.clear();
  }
}
