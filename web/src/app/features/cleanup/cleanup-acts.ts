import { Injectable, inject } from '@angular/core';
import { CleanupApi, CleanupRule, CleanupRuleInput, CleanupRun, CleanupScope } from '../../api/cleanup-api';
import { Confirm } from '../../shared/confirm-dialog';
import { formatSize } from '../packages/format-size';
import { CleanupUnit, runOpen, units } from './cleanup-model';

/** How long an act waits for a preview before it asks: a preview of a large repository may take longer, and is then read on the rule's page. */
export const PREVIEW_WAIT_MS = 60_000;
/** How often an act reads a preview it waits for. */
export const PREVIEW_POLL_MS = 1_000;

/** The input that stores a rule as it is, with `enabled` changed or kept: what a switch of the rule and the editor's save send. */
export function inputOfRule(r: CleanupRule, enabled: boolean = r.enabled): CleanupRuleInput {
  return {
    key: r.key,
    description: r.description,
    enabled,
    lifetime: r.lifetime,
    ...(r.lifetime === 'permanent' ? { schedule: r.schedule ?? '' } : { runAt: r.runAt }),
    action: r.action,
    ...(r.action === 'schedule' ? { execute: r.execute } : {}),
    spec: r.spec,
  };
}

/**
 * The acts of a cleanup rule that ask before they delete (storage.md R-STOR-041, Q-STOR-546): a preview the act waits for, the
 * question with the preview's numbers before a run that deletes, and the question with the count before the scheduled versions are
 * deleted. The pages and the editor share them.
 */
@Injectable({ providedIn: 'root' })
export class CleanupActs {
  private readonly api = inject(CleanupApi);
  private readonly confirm = inject(Confirm);

  /** Starts a preview of the stored rule and waits for its end; the run as it ended, or as it stands when the wait is over. */
  async preview(scope: CleanupScope, key: string, wait: number = PREVIEW_WAIT_MS): Promise<CleanupRun> {
    let run = await this.api.run(scope, key, true);
    const until = Date.now() + wait;
    while (runOpen(run) && Date.now() < until) {
      await new Promise((resolve) => setTimeout(resolve, PREVIEW_POLL_MS));
      run = await this.api.getRun(run.id);
    }
    return run;
  }

  /**
   * Asks before a run that deletes, with what its preview selected: the count, the bytes and the bytes it frees. Null answers a
   * cancel; a preview that selected nothing asks nothing and answers false (nothing to delete).
   */
  async confirmDelete(
    run: { readonly selected: number; readonly bytes: number; readonly bytesFreed: number },
    unit: CleanupUnit,
    where: string,
  ): Promise<boolean | null> {
    if (run.selected === 0) return false;
    const n = units(run.selected, unit);
    const size = formatSize(run.bytes);
    const freed = formatSize(run.bytesFreed);
    const answer = await this.confirm.ask({
      title: $localize`:@@cleanup.confirm-delete.title:Delete ${n}:units:?`,
      lines: [
        $localize`:@@cleanup.confirm-delete.text:The rule deletes ${n}:units: of ${where}:where: now: ${size}:size:, of which ${freed}:freed: are freed once no other version holds the content.`,
        $localize`:@@cleanup.confirm-delete.final:A deleted version cannot be brought back from here. The newest version of every package stays.`,
      ],
      confirmLabel: $localize`:@@cleanup.confirm-delete.action:Delete ${n}:units:`,
    });
    return answer ? true : null;
  }

  /** Asks before the versions a rule scheduled for deletion are deleted, with their count. */
  async confirmExecute(rule: CleanupRule, unit: CleanupUnit): Promise<boolean> {
    const n = units(rule.marks, unit);
    const key = rule.key;
    const answer = await this.confirm.ask({
      title: $localize`:@@cleanup.confirm-execute.title:Delete ${n}:units: now?`,
      lines: [
        $localize`:@@cleanup.confirm-execute.text:The rule ${key}:rule: scheduled ${n}:units: for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its package, stays.`,
        $localize`:@@cleanup.confirm-delete.final:A deleted version cannot be brought back from here. The newest version of every package stays.`,
      ],
      confirmLabel: $localize`:@@cleanup.confirm-execute.action:Delete ${n}:units:`,
    });
    return !!answer;
  }
}
