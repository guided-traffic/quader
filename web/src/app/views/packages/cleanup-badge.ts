import { NgComponentOutlet } from '@angular/common';
import { Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import type { ScheduledDeletion } from '../../api/cleanup-api';
import { splitRef } from '../../api/refs';
import { versionCommands } from '../../features/packages/package-links';
import { formatTime, stampSentence } from '../../shared/time-format';
import { Tooltip } from '../../shared/ui/tooltip';
import { CLEANUP_MARK_ACTS, CleanupMarkActsInputs } from '../acts';

/**
 * The badge of a version or a file a cleanup rule scheduled for deletion (storage.md R-STOR-041, Q-STOR-798, Q-STOR-803, the owner's
 * "geplante Löschung" of #82): **Deletion scheduled** with the time it is deleted, or alone while the deletion waits for the rule's button;
 * its tooltip names the rule, when it was scheduled and what keeps it. A file of a package version carries its version's mark (Q-STOR-803): the
 * badge is a link to the version's page and its tooltip names the version the file is deleted with. A recipe revision of a Conan version
 * carries its own in the tab **Revisions** (Q-CONAN-10510), and its tooltip says what goes with it. Beside it the page's acts
 * (`CLEANUP_MARK_ACTS`, Q-UI-2153): the rule's link for a reader who may open its page and **Keep** for one who may delete, both decided in
 * the repository the mark names; the Bastion provides no act and what a Bastion shows carries no mark. Every format's version list and
 * version page shows it, a version page beside each repository that holds a marked row (Q-UI-2143), and a file's page and folder.
 */
@Component({
  selector: 'quader-cleanup-badge',
  imports: [Tooltip, NgComponentOutlet, RouterLink],
  template: `
    @if (cleanup(); as c) {
      @if (versionLink(); as link) {
        <a class="badge warn cleanup-badge" data-testid="cleanup-badge" [routerLink]="link" [quaderTooltip]="tip()"
          ><span class="material-icons" aria-hidden="true">auto_delete</span>{{ text() }}</a
        >
      } @else {
        <span class="badge warn cleanup-badge" tabindex="0" data-testid="cleanup-badge" [quaderTooltip]="tip()"
          ><span class="material-icons" aria-hidden="true">auto_delete</span>{{ text() }}</span
        >
      }
      @if (acts?.offered() && actInputs(); as k) {
        <ng-container *ngComponentOutlet="acts!.component; inputs: k" />
      }
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    /* The badge that leads to its version keeps the badge's own look: the page's link rule (a file's facts, a folder's row) drew its text
       in the link colour, which failed the contrast on the badge's paper in the dark scheme. */
    a.badge.warn.cleanup-badge {
      display: inline-flex;
      color: var(--badge-fg);
      text-decoration: none;
    }
    a.badge.warn.cleanup-badge:is(:hover, :focus-visible) {
      text-decoration: underline;
    }
  `,
})
export class CleanupBadge {
  /** The member `cleanup` of the version's or the file's read; nothing is drawn without it. */
  readonly cleanup = input<ScheduledDeletion | null | undefined>(null);
  /** The mark is on a file's read: its own (a format without versions) says the file is kept, its version's links the version. */
  readonly file = input(false);
  /** The mark is on a recipe revision of a Conan version: the version stays while it has another. */
  readonly revision = input(false);
  /**
   * A row of a list: the day of the deletion without its time, so that the badge stays as narrow as the list's other marks (a table of
   * versions keeps its columns at 1,024 px, Q-UI-450); the time is the tooltip's, and the rule's link stays off the row.
   */
  readonly compact = input(false);
  /** Called once the version was kept: the page reads it again. */
  readonly changed = input<() => void>(() => undefined);

  protected readonly acts = inject(CLEANUP_MARK_ACTS, { optional: true });

  /** The page of the version a file is deleted with, in the project of the repository the mark deletes from; null for any other mark. */
  protected readonly versionLink = computed<string[] | null>(() => {
    const c = this.cleanup();
    const v = c?.version;
    return c && v ? versionCommands(splitRef(c.repository).project, v.format, v.key, v.version) : null;
  });

  protected readonly text = computed(() => {
    const at = this.cleanup()?.executeAt;
    if (!at) return $localize`:@@cleanup.badge:Deletion scheduled`;
    if (this.compact()) {
      const day = formatTime(at, { part: 'date' });
      return $localize`:@@cleanup.badge-day:Deletion ${day}:day:`;
    }
    // Today's word cased by the translation's words before it (Q-UI-2419): "Deletion scheduled for today 8:49 AM", German "Löschung
    // geplant: Heute 8:49 Uhr".
    return stampSentence(at, (time) => $localize`:@@cleanup.badge-at:Deletion scheduled for ${time}:time:`);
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
    if (this.revision()) {
      const of = $localize`:@@cleanup.badge.of-revision:This recipe revision is deleted with its binaries; the version's other revisions stay.`;
      return `${of} ${by} ${when}`;
    }
    if (!c.version) return `${by} ${when}`;
    const name = c.version.name;
    const version = c.version.version;
    const of = $localize`:@@cleanup.badge.of-version:The file is deleted with its version ${name}:name: ${version}:version:.`;
    return `${of} ${by} ${when}`;
  });

  protected readonly actInputs = computed<CleanupMarkActsInputs | null>(() => {
    const c = this.cleanup();
    return c ? { mark: c, changed: this.changed(), file: this.file() && !c.version, revision: this.revision(), compact: this.compact() } : null;
  });
}
