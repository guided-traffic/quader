import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { StorageCapacitySettings, StorageSettingsApi } from '../api/storage-settings-api';
import { LIVE_SLOW_MS, live } from '../core/live-refresh';
import { SessionStore } from '../core/session-store';
import { formatSize } from '../features/packages/format-size';

/**
 * The administrators' notice of the capacity guard (storage.md R-STOR-029, the plan's P16 of #68): above the content of every screen,
 * for a reader of the installation's settings (`settings:read`), while the stored bytes are at or above the guard's warning level, with
 * the figures and a link to the section Capacity of the storage settings. Read every `LIVE_SLOW_MS` while seen (R-UI-213); a failed
 * read keeps what was shown. It is not the administrator's own banner (`/api/v1/system/banner`), which nobody has to write for this.
 */
@Component({
  selector: 'quader-capacity-notice',
  imports: [RouterLink],
  template: `
    @if (shown(); as c) {
      <section
        class="banner"
        role="region"
        data-kind="capacity"
        [attr.data-severity]="c.state === 'limit' ? 'critical' : 'warning'"
        i18n-aria-label="@@capacity-notice.label"
        aria-label="Storage notice"
      >
        <span class="material-icons icon" aria-hidden="true">{{ c.state === 'limit' ? 'error' : 'warning' }}</span>
        <p>
          @if (c.state === 'limit') {
            <strong class="lead" i18n="@@capacity-notice.limit-lead">Storage full.</strong>&ngsp;<ng-container i18n="@@capacity-notice.limit"
              >It holds {{ size(c.usedBytes ?? 0) }} of {{ size(c.capacityBytes ?? 0) }} ({{ share(c) }}&nbsp;%): uploads and new downloads into a cache are refused.</ng-container
            >
          } @else {
            <strong class="lead" i18n="@@capacity-notice.warning-lead">Storage nearly full.</strong>&ngsp;<ng-container i18n="@@capacity-notice.warning"
              >It holds {{ size(c.usedBytes ?? 0) }} of {{ size(c.capacityBytes ?? 0) }} ({{ share(c) }}&nbsp;%): mirrors and bulk downloads add nothing, and from {{ c.limitPercent }}&nbsp;% uploads are refused.</ng-container
            >
          }
          <a routerLink="/admin/settings/storage" fragment="capacity" i18n="@@capacity-notice.link">Storage settings</a>
        </p>
      </section>
    }
  `,
  styles: `
    .banner {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      padding: var(--quader-space-2) var(--quader-space-4);
      background: var(--quader-badge-warn-bg);
      color: var(--quader-badge-warn-fg);
    }
    .banner[data-severity='critical'] {
      background: var(--quader-badge-bad-bg);
      color: var(--quader-badge-bad-fg);
    }
    p {
      margin: 0;
    }
    /* The link stands after the sentence with a word's space; the template's whitespace between the branches and it collapses. */
    .banner a {
      margin-inline-start: 0.3em;
      color: inherit;
      text-decoration: underline;
      white-space: nowrap;
    }
    .icon {
      flex: none;
      font-size: 1.25em;
      line-height: var(--quader-line);
    }
  `,
})
export class CapacityNotice {
  private readonly api = inject(StorageSettingsApi);
  private readonly session = inject(SessionStore);

  private readonly capacity = signal<StorageCapacitySettings | null>(null);
  private readonly reader = computed(() => this.session.has('settings:read'));
  /** The guard while it is at or above its warning level, for a reader of the settings. */
  protected readonly shown = computed(() => {
    const c = this.capacity();
    return this.reader() && c && (c.state === 'warning' || c.state === 'limit') && c.capacityBytes ? c : null;
  });
  protected readonly size = formatSize;

  constructor() {
    const l = live({ reload: () => this.read(), every: () => LIVE_SLOW_MS, when: () => this.reader() });
    // The first read is the notice's own, and again when the session gains or loses the permission.
    effect(() => {
      this.reader();
      untracked(() => void l.now());
    });
  }

  /** The share of the capacity stored, as a whole percent rounded down. */
  protected share(c: StorageCapacitySettings): number {
    return c.capacityBytes ? Math.floor(((c.usedBytes ?? 0) / c.capacityBytes) * 100) : 0;
  }

  private async read(): Promise<void> {
    if (!this.reader()) {
      this.capacity.set(null);
      return;
    }
    this.capacity.set((await this.api.get()).settings.capacity);
  }
}
