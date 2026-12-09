import { Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { UpstreamRepository } from '../../api/upstream-api';
import { SessionStore } from '../../core/session-store';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { Tooltip } from '../../shared/ui/tooltip';
import { offListedHint, offStoredHint } from './upstream-words';

/**
 * The status of a well-known repository as symbols (R-UI-187, the owner of 2026-12-03): the Bastion's tower while a Bastion distributes
 * it (`<quader-distribution-mark>`, R-UI-271); `link_off` while it is off and virtual repositories list it, which then get nothing from
 * it; `inventory_2`, the cache's symbol of the tab Upstream, while it is off and its cache still holds artifacts that take storage, for a
 * writer a link to the registry's line **Cache**, where it is deleted (Q-REPO-505). Each
 * explains itself on hover and on focus, and a tap pins its tooltip (R-UI-267); its sentence is its accessible name. Nothing where
 * nothing applies.
 *
 *   <quader-upstream-status [registry]="row" />
 *   <quader-upstream-status [registry]="item" [bastion]="false" />   (the registry's page, whose level carries the tower)
 */
@Component({
  selector: 'quader-upstream-status',
  imports: [DistributionMark, RouterLink, Tooltip],
  host: { class: 'upstream-status' },
  template: `
    @if (bastion()) {
      <quader-distribution-mark [bastions]="registry().bastions" />
    }
    @if (listed(); as t) {
      <span class="material-icons inline warn" role="img" tabindex="0" data-testid="status-off-listed" [attr.aria-label]="t" [quaderTooltip]="t" [quaderTooltipPin]="true"
        >link_off</span
      >
    }
    @if (stored(); as t) {
      @if (cacheLink(); as to) {
        <a class="material-icons inline" data-testid="status-off-stored" [routerLink]="to" fragment="cache" [attr.aria-label]="t" [quaderTooltip]="t"
          >inventory_2</a
        >
      } @else {
        <span class="material-icons inline" role="img" tabindex="0" data-testid="status-off-stored" [attr.aria-label]="t" [quaderTooltip]="t" [quaderTooltipPin]="true"
          >inventory_2</span
        >
      }
    }
  `,
  styles: `
    /* The symbols on one line, 8 px apart: the gap and an inline icon's own 4 px after it. The last one's 4 px is taken back, so
       the symbols end where the column ends. */
    :host {
      display: inline-flex;
      gap: var(--quader-space-1);
      vertical-align: top;
      margin-inline-end: calc(-1 * var(--quader-space-1));
      white-space: nowrap;
    }
    span.material-icons {
      cursor: default;
    }
    a.material-icons {
      color: inherit;
      text-decoration: none;
    }
  `,
})
export class UpstreamStatus {
  private readonly session = inject(SessionStore);
  readonly registry = input.required<Pick<UpstreamRepository, 'key' | 'kind' | 'state' | 'bastions' | 'listedBy' | 'listedByNames' | 'storedFiles' | 'storedBytes'>>();
  /** The Bastion's tower among the symbols; false where the level beside it carries it already. */
  readonly bastion = input(true);
  /** Whether the cache's symbol leads to the registry's line **Cache**; false on that page itself. */
  readonly link = input(true);

  /** For a writer, the cache's symbol is the way to **Delete cache** on the registry's page (Q-REPO-505); a system repository has none. */
  protected readonly cacheLink = computed(() => {
    const r = this.registry();
    return this.link() && r.kind !== 'system' && this.session.has('repositories:write-config') ? ['/admin/upstream', r.key] : null;
  });

  protected readonly listed = computed(() => offListedHint(this.registry()));
  protected readonly stored = computed(() => offStoredHint(this.registry()));
}
