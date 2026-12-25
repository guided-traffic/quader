import { ChangeDetectionStrategy, Component, computed, input, signal } from '@angular/core';
import { CopyButton } from '../../shared/copy-button';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { DetailPopover } from '../../shared/ui/detail-popover';
import { NoValue } from '../../shared/ui/no-value';
import { TimeAgo } from '../../shared/ui/time-ago';
import { EARLIER_SHOWN } from './earlier-images';
import { MavenBuild, pinnedVersion } from './maven-facts';
import { VersionSize } from './version-size';

/**
 * **Earlier builds** of a snapshot version (formats/maven.md R-MVN-009, R-MVN-021, Q-MVN-46): its builds below the newest, newest first,
 * each named by its number and when it was built, with its size and, for a caller who is told it (Q-SIG-2240), who deployed it. The build's
 * stamp and the version a POM pins it by
 * open from the row's details button (R-UI-256, R-UI-283), each with its copy action. Ten rows, then **Show all** grows the page
 * (R-UI-215). The data come with the version's page, which reads them again while it is seen (R-UI-213) and shows the spinner while it
 * loads (R-UI-217).
 */
@Component({
  selector: 'quader-maven-builds',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CopyButton, DataTable, DetailPopover, NoValue, TimeAgo, VersionSize],
  template: `
    <h2 class="builds-heading" i18n="@@pkg.maven.builds.heading">Earlier builds</h2>
    <p class="hint" i18n="@@pkg.maven.builds.hint">Each stays downloadable while it is kept. The version resolves to its newest build.</p>
    <quader-data-table class="maven-builds" [caption]="caption" [columns]="columns()" [empty]="false" data-testid="maven-builds">
      @for (b of shown(); track b.build) {
        <tr>
          <th scope="row"
            ><span class="build"
              ><ng-container i18n="@@pkg.maven.builds.name">Build {{ b.number }}</ng-container>&ngsp;<span class="secondary"
                ><ng-container i18n="@@pkg.maven.builds.built">built <quader-time-ago [at]="b.builtAt" absolute="title" /></ng-container
                ><span class="details"
                  ><button
                    class="btn btn-icon btn-tertiary details-button"
                    [quaderDetailPopover]="card"
                    [attr.aria-label]="detailsLabel(b)"
                    [attr.title]="detailsLabel(b)"
                  >
                    <span class="material-icons" aria-hidden="true">fingerprint</span>
                  </button></span
                ></span
              ></span
            >
            <ng-template #card>
              <dl class="build-facts">
                <dt i18n="@@pkg.maven.builds.stamp">Build stamp</dt>
                <dd><code translate="no">{{ b.build }}</code><quader-copy-button class="on-line" [value]="b.build" [label]="copyStamp" [quiet]="true" /></dd>
                <dt i18n="@@pkg.maven.builds.pin">Version that names this build</dt>
                <dd><code translate="no">{{ pinned(b) }}</code><quader-copy-button class="on-line" [value]="pinned(b)" [label]="copyPin" [quiet]="true" /></dd>
              </dl>
            </ng-template>
          </th>
          <td class="num"><quader-version-size [bytes]="b.size" /></td>
          @if (named()) {
            <td>
              @if (b.uploader) {
                <span translate="no">{{ b.uploader }}</span>
              } @else {
                <quader-no-value />
              }
            </td>
          }
        </tr>
      }
    </quader-data-table>
    @if (builds().length > shown().length) {
      <p class="more">
        <button class="btn btn-default btn-sm" type="button" (click)="all.set(true)" data-testid="maven-builds-all">{{ showAllText() }}</button>
      </p>
    } @else if (count() > builds().length) {
      <p class="hint" i18n="@@pkg.maven.builds.newest">The {{ builds().length }}&nbsp;newest of {{ count() }} are listed.</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .builds-heading {
      margin-block: var(--quader-space-6) 0;
    }
    .hint {
      margin: var(--quader-space-1) 0 var(--quader-space-2);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .more {
      margin: var(--quader-space-2) 0 0;
    }
    .build {
      font-weight: 600;
    }
    .build .secondary {
      font-weight: normal;
      color: var(--quader-text-muted);
    }
    /* The details button stands at the end of the row's name line, in the box of a file's checksums button (R-UI-283, R-UI-175). */
    .details {
      display: inline-flex;
      flex: none;
      margin-block: calc((var(--quader-line) - 24px) / 2);
      margin-inline-start: var(--quader-space-1);
      vertical-align: top;
    }
    .details-button {
      inline-size: 24px;
      block-size: 24px;
      min-block-size: 24px;
      padding: 0;
    }
    .details-button .material-icons {
      font-size: 1rem;
    }
    .build-facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-2) var(--quader-space-3);
      margin: 0;
      /* At most the card's content box (detail-popover.ts): the window less its gutters, the card's padding and its border of 1 px a
         side; without the border the facts were 2 px wider than the card at 390 px and the card scrolled sideways by them. */
      min-inline-size: min(24rem, calc(100vw - 4 * var(--quader-space-4) - 2px));
    }
    .build-facts dt {
      color: var(--quader-text-muted);
    }
    .build-facts dd {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin: 0;
      min-inline-size: 0;
    }
    .build-facts code {
      overflow-wrap: anywhere;
    }
  `,
})
export class MavenBuildsBlock {
  /** The snapshot version's earlier builds, newest first, as the version's metadata gives them. */
  readonly builds = input.required<readonly MavenBuild[]>();
  /** How many there are; more than `builds` when the page carries only the newest hundred (Q-MVN-40). */
  readonly count = input.required<number>();
  /** The snapshot version, `4.3-SNAPSHOT`: the version a POM pins a build by is made of it. */
  readonly version = input.required<string>();

  /** Ten rows, or every row the page carries once **Show all** was chosen. */
  protected readonly all = signal(false);
  protected readonly shown = computed(() => (this.all() ? this.builds() : this.builds().slice(0, EARLIER_SHOWN)));
  protected readonly showAllText = computed(() =>
    this.count() > this.builds().length
      ? $localize`:@@pkg.earlier.all-newest:Show the ${this.builds().length}:shown:\u00a0newest of ${this.count()}:count:`
      : $localize`:@@pkg.earlier.all:Show all ${this.count()}:count:`,
  );

  protected readonly caption = $localize`:@@pkg.maven.builds.caption:Earlier builds of this snapshot version`;
  protected readonly copyStamp = $localize`:@@pkg.maven.builds.copy-stamp:Copy the build stamp`;
  protected readonly copyPin = $localize`:@@pkg.maven.builds.copy-pin:Copy the version`;
  /** Some listed build names who deployed it; else the column is left out. */
  protected readonly named = computed(() => this.builds().some((b) => b.uploader !== ''));
  protected readonly columns = computed((): readonly TableColumn[] => [
    { id: 'build', label: $localize`:@@pkg.maven.builds.col.build:Build`, prefer: true, width: '14rem' },
    { id: 'size', label: $localize`:@@pkg.earlier.col.size:Size`, numeric: true },
    ...(this.named() ? [{ id: 'uploader', label: $localize`:@@pkg.maven.builds.col.uploader:Deployed by` }] : []),
  ]);

  protected pinned(b: MavenBuild): string {
    return pinnedVersion(this.version(), b.build);
  }

  protected detailsLabel(b: MavenBuild): string {
    return $localize`:@@pkg.maven.builds.details:Stamp of build ${b.number}:number:`;
  }
}
