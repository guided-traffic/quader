import { Component, computed, input } from '@angular/core';
import { UpstreamRepository } from '../../api/upstream-api';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { Tooltip } from '../../shared/ui/tooltip';
import { offListedHint, offStoredHint } from './upstream-words';

/**
 * The status of a well-known repository as symbols (R-UI-187, the owner of 2026-12-03): the Bastion's tower while a Bastion distributes
 * it (`<quader-distribution-mark>`, R-UI-271); `link_off` while it is off and virtual repositories list it, which then get nothing from
 * it; `inventory_2`, the cache's symbol of the tab Upstream, while it is off and its cache still holds artifacts that take storage. Each
 * explains itself on hover and on focus, and a tap pins its tooltip (R-UI-267); its sentence is its accessible name. Nothing where
 * nothing applies.
 *
 *   <quader-upstream-status [registry]="row" />
 *   <quader-upstream-status [registry]="item" [bastion]="false" />   (the registry's page, whose level carries the tower)
 */
@Component({
  selector: 'quader-upstream-status',
  imports: [DistributionMark, Tooltip],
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
      <span class="material-icons inline" role="img" tabindex="0" data-testid="status-off-stored" [attr.aria-label]="t" [quaderTooltip]="t" [quaderTooltipPin]="true"
        >inventory_2</span
      >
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
    .material-icons {
      cursor: default;
    }
  `,
})
export class UpstreamStatus {
  readonly registry = input.required<Pick<UpstreamRepository, 'state' | 'bastions' | 'listedBy' | 'listedByNames' | 'storedFiles' | 'storedBytes'>>();
  /** The Bastion's tower among the symbols; false where the level beside it carries it already. */
  readonly bastion = input(true);

  protected readonly listed = computed(() => offListedHint(this.registry()));
  protected readonly stored = computed(() => offStoredHint(this.registry()));
}
