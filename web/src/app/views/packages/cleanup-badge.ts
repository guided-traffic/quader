import { NgComponentOutlet } from '@angular/common';
import { Component, computed, inject, input } from '@angular/core';
import type { ScheduledDeletion } from '../../api/cleanup-api';
import { formatTime } from '../../shared/time-format';
import { Tooltip } from '../../shared/ui/tooltip';
import { CLEANUP_KEEP_ACT, CleanupKeepActInputs } from '../acts';

/**
 * The badge of a version or a generic file a cleanup rule scheduled for deletion (storage.md R-STOR-041, Q-STOR-798, the owner's "geplante
 * Löschung" of #82): **Deletion scheduled** with the time it is deleted, or alone while the deletion waits for the rule's button; its
 * tooltip names the rule, when it was scheduled and what keeps it. Beside it the page's **Keep** (`CLEANUP_KEEP_ACT`), for a reader who
 * may delete it; the Bastion provides no act and what a Bastion shows carries no mark. Every format's version list and version page shows
 * it, a version page beside each repository that holds a marked row (Q-UI-2143), and a generic file's page and folder.
 */
@Component({
  selector: 'quader-cleanup-badge',
  imports: [Tooltip, NgComponentOutlet],
  template: `
    @if (cleanup(); as c) {
      <span class="badge warn cleanup-badge" tabindex="0" data-testid="cleanup-badge" [quaderTooltip]="tip()"
        ><span class="material-icons" aria-hidden="true">auto_delete</span>{{ text() }}</span
      >
      @if (keepAct?.offered() && keepInputs(); as k) {
        <ng-container *ngComponentOutlet="keepAct!.component; inputs: k" />
      }
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class CleanupBadge {
  /** The member `cleanup` of the version's or the file's read; nothing is drawn without it. */
  readonly cleanup = input<ScheduledDeletion | null | undefined>(null);
  /** The repositories that hold the version or the file: Keep is offered to a reader who may delete it in one of them. */
  readonly repositories = input<readonly string[]>([]);
  /** The mark is a file's, of a format without versions: Keep says that the file is kept. */
  readonly file = input(false);
  /**
   * A row of a list: the day of the deletion without its time, so that the badge stays as narrow as the list's other marks (a table of
   * versions keeps its columns at 1,024 px, H-2173); the time is the tooltip's.
   */
  readonly compact = input(false);
  /** Called once the version was kept: the page reads it again. */
  readonly changed = input<() => void>(() => undefined);

  protected readonly keepAct = inject(CLEANUP_KEEP_ACT, { optional: true });

  protected readonly text = computed(() => {
    const at = this.cleanup()?.executeAt;
    if (!at) return $localize`:@@cleanup.badge:Deletion scheduled`;
    if (this.compact()) {
      const day = formatTime(at, { part: 'date' });
      return $localize`:@@cleanup.badge-day:Deletion ${day}:day:`;
    }
    const time = formatTime(at, { part: 'stamp' });
    return $localize`:@@cleanup.badge-at:Deletion scheduled for ${time}:time:`;
  });

  protected readonly tip = computed(() => {
    const c = this.cleanup();
    if (!c) return '';
    const rule = c.rule;
    const marked = formatTime(c.markedAt);
    const by =
      c.scope === 'instance'
        ? $localize`:@@cleanup.badge.by-instance:Scheduled for deletion on ${marked}:time: by the instance-wide cleanup rule ${rule}:rule:.`
        : $localize`:@@cleanup.badge.by-rule:Scheduled for deletion on ${marked}:time: by the cleanup rule ${rule}:rule:.`;
    const at = c.executeAt ? formatTime(c.executeAt) : '';
    const when = c.executeAt
      ? $localize`:@@cleanup.badge.when-at:It is deleted on ${at}:time:, unless a client downloads it before or someone keeps it.`
      : $localize`:@@cleanup.badge.when-button:It is deleted when someone deletes the rule's scheduled versions, unless a client downloads it before or someone keeps it.`;
    return `${by} ${when}`;
  });

  protected readonly keepInputs = computed<CleanupKeepActInputs | null>(() => {
    const c = this.cleanup();
    return c ? { markId: c.markId, repositories: this.repositories(), changed: this.changed(), file: this.file() } : null;
  });
}
