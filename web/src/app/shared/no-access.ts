import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Params, RouterLink } from '@angular/router';
import { ApiError } from '../api/problem';
import { LIVE_IDLE_MS, live } from '../core/live-refresh';
import { CopyButton } from './copy-button';
import { FAILURE_WORDS, callText, callsOf } from './failure-report';
import { TechnicalDetails } from './technical-details';

/** What a refused read was about: the sentence of the state names it. */
export type NoAccessSubject = 'repository' | 'item' | 'package' | 'version' | 'project';

/** The address of the admin area's explainer, as an entry point links it (R-UI-003). */
export interface NoAccessExplain {
  readonly commands: readonly string[];
  readonly queryParams: Params;
}

/**
 * Whether a failed read is a refusal the no-access state answers (R-UI-003, Q-UI-1812): `404` (a missing coordinate and one the reader
 * may not read answer alike, R-AUTHZ-016) or `403` (a refused read of a repository whose `hideExistence` is off, R-AUTHZ-017).
 */
export function isNoAccess(error: ApiError | null | undefined): boolean {
  return error?.status === 404 || error?.status === 403;
}

/**
 * The no-access state (R-UI-003, Q-UI-1812): what a signed-in reader sees where the page of a repository, a file or folder, a package, a
 * version or a project (Q-UI-1903) answers a read with `404` or `403`. A `404` is the same answer for what does not exist and for what the
 * reader may not read (R-AUTHZ-016), so the state says both and never which; only a `403`, whose answer already said that the
 * coordinate exists, says "No access". It names who can help, folds the answer's status, call and request ID under **Technical details**, and reads again by itself
 * once a minute while it is seen (R-UI-213), so the page appears once access is granted. `explain` is the entry into **Explain access**
 * (Q-UI-1813) that the page offers a reader who may explain: the reader's own account on this coordinate; the state itself reads no
 * session, so a view of the Bastion could show it too.
 */
@Component({
  selector: 'quader-no-access',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CopyButton, RouterLink, TechnicalDetails],
  template: `
    <section class="no-access" [class.top]="level() === 1" data-testid="no-access" [attr.aria-labelledby]="headingId">
      <span class="material-icons mark" aria-hidden="true">{{ hidden() ? 'search_off' : 'lock' }}</span>
      <div class="body">
        @if (level() === 1) {
          <h1 [id]="headingId" tabindex="-1">{{ heading() }}</h1>
        } @else {
          <h2 [id]="headingId">{{ heading() }}</h2>
        }
        <p class="sentence">{{ sentence() }}</p>
        @if (hidden()) {
          <p class="muted" i18n="@@no-access.why">Quader answers both the same way, so that an address does not tell anyone what exists.</p>
        }
        <p class="muted">{{ help() }}</p>
        @if (explain(); as e) {
          <p class="explain">
            <a class="btn btn-default" [routerLink]="e.commands" [queryParams]="e.queryParams" data-testid="no-access-explain" i18n="@@explain.access"
              >Explain access</a
            >
          </p>
        }
        <quader-technical-details>
          <dl class="facts">
            <dt>{{ words.status }}</dt>
            <dd><code translate="no">{{ error().status }}</code></dd>
            @if (call(); as c) {
              <dt>{{ words.call }}</dt>
              <dd><code class="call" translate="no">{{ c }}</code></dd>
            }
            @if (error().requestId; as id) {
              <dt>{{ words.requestId }}</dt>
              <dd>
                <span class="request">
                  <code translate="no">{{ id }}</code>
                  <quader-copy-button [value]="id" [label]="copyIdLabel" [quiet]="true" />
                </span>
              </dd>
            }
          </dl>
        </quader-technical-details>
      </div>
    </section>
  `,
  styles: `
    :host {
      display: block;
    }
    /* The heading's size, which the mark stands on: a page's own heading (level 1), or one below a page's header. */
    .no-access {
      --no-access-heading: var(--quader-heading-2);
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-4);
      margin-block: var(--quader-space-5);
    }
    .no-access.top {
      --no-access-heading: var(--quader-heading-1);
    }
    /* The mark stands on the middle of the heading's first line (R-UI-175), whatever the heading's size at this width. */
    .mark {
      flex: none;
      font-size: 2rem;
      margin-block-start: calc((1.25 * var(--no-access-heading) - 2rem) / 2);
      color: var(--quader-text-muted);
    }
    .body {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    h1,
    h2 {
      margin: 0;
      font-size: var(--no-access-heading);
      line-height: 1.25;
    }
    /* The copy button stands on the middle of the request ID's line (R-UI-175), as in the error notice. */
    .request {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .request code {
      min-inline-size: 0;
    }
    .request quader-copy-button {
      flex: none;
      margin-block: calc((var(--quader-line) - 2rem) / 2);
    }
    p {
      margin: 0;
    }
    .muted {
      color: var(--quader-text-muted);
    }
    .explain {
      margin-block-start: var(--quader-space-2);
    }
    /* A call names a path, which breaks anywhere rather than widen the page. */
    .call {
      overflow-wrap: anywhere;
    }
  `,
})
export class NoAccess {
  /** The refused read: `404` or `403`. */
  readonly error = input.required<ApiError>();
  /** What the page is about. */
  readonly subject = input<NoAccessSubject>('repository');
  /** The heading's level: 1 where the page has no header of its own (a repository's page), 2 below one. */
  readonly level = input<1 | 2>(2);
  /** The entry into **Explain access**, for a reader who may explain (Q-UI-1813); null offers none. */
  readonly explain = input<NoAccessExplain | null>(null);
  /** Read the refused coordinate again: emitted once a minute while the state is seen (R-UI-213). */
  readonly retry = output<void>();

  protected readonly words = FAILURE_WORDS;
  protected readonly copyIdLabel = $localize`:@@error.copy-request-id:Copy request ID`;
  protected readonly headingId = `no-access-${nextId++}`;
  /** A `404`: what does not exist and what the reader may not read are one answer. */
  protected readonly hidden = computed(() => this.error().status !== 403);
  protected readonly call = computed(() => {
    const c = callsOf([this.error()])[0];
    return c ? callText(c) : null;
  });

  protected readonly heading = computed(() =>
    this.hidden() ? $localize`:@@no-access.heading-hidden:Not found, or no access` : $localize`:@@no-access.heading:No access`,
  );

  protected readonly sentence = computed(() => {
    const hidden = this.hidden();
    switch (this.subject()) {
      case 'item':
        return hidden
          ? $localize`:@@no-access.item-hidden:This file or folder does not exist, or you may not read it.`
          : $localize`:@@no-access.item:You may not read this file or folder.`;
      case 'package':
        return hidden
          ? $localize`:@@no-access.package-hidden:This package does not exist in this project, or you may not read it.`
          : $localize`:@@no-access.package:You may not read this package.`;
      case 'version':
        return hidden
          ? $localize`:@@no-access.version-hidden:This version does not exist, or you may not read it.`
          : $localize`:@@no-access.version:You may not read this version.`;
      case 'project':
        return hidden
          ? $localize`:@@no-access.project-hidden:This project does not exist, or you may not see it.`
          : $localize`:@@no-access.project:You may not see this project.`;
      default:
        return hidden
          ? $localize`:@@no-access.repository-hidden:This repository does not exist, or you may not read it.`
          : $localize`:@@no-access.repository:You may not read this repository.`;
    }
  });

  /** Who can help: a 404 names no project, which may not exist; a 403's coordinate exists, so its project's Owner can. */
  protected readonly help = computed(() =>
    this.hidden()
      ? $localize`:@@no-access.help-hidden:If you need it, ask whoever gave you the address, or an administrator, for access. The page shows it by itself once you may read it.`
      : $localize`:@@no-access.help:Ask an Owner of the project, or an administrator, for access. The page shows it by itself once you may read it.`,
  );

  constructor() {
    // Access granted while the state is seen shows the page without a reload (R-UI-213): once a minute, as a quiet view does.
    live({
      reload: async () => this.retry.emit(),
      every: () => LIVE_IDLE_MS,
    });
  }
}

let nextId = 1;
