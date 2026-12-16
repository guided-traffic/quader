import { Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';

/**
 * What a cleanup rule means on a remote repository (storage.md R-STOR-037, the warning `remote_cache`), said once on the tab **Cleanup**,
 * on a rule's page and in its editor: a rule removes content from the cache, which a client's next request fetches again. A remote in mode
 * mirror also fetches it at its next pass (repositories-and-proxy.md R-REPO-050), so the note says so and links to the section **Mirror** of
 * the repository's settings, where what the mirror covers is narrowed.
 */
@Component({
  selector: 'quader-cleanup-remote-note',
  imports: [RouterLink],
  template: `
    <p class="banner-warning" role="note" data-testid="cleanup-remote">
      <span class="material-icons inline warn" aria-hidden="true">warning</span>
      <span>
        <ng-container i18n="@@cleanup.remote-warning"
          >A cleanup rule removes content from this remote repository's cache. A client's next request fetches a removed version again from
          the upstream, but a version the upstream no longer has is gone for good.</ng-container
        >
        @if (mirror()) {
          &ngsp;<ng-container i18n="@@cleanup.remote-mirror"
            >This repository mirrors its upstream: the mirror's next pass fetches again what it covers, also what a rule removed.</ng-container
          >&ngsp;<a data-testid="cleanup-mirror-link" [routerLink]="settings()" fragment="mirror" i18n="@@cleanup.remote-mirror-link"
            >Change what the mirror covers</a
          >
        }
      </span>
    </p>
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class CleanupRemoteNote {
  /** The repository, as `project/key`. */
  readonly repository = input.required<string>();
  /** Whether the remote runs in mode mirror. */
  readonly mirror = input(false);

  protected readonly settings = computed(() => {
    const [project, key] = this.repository().split('/');
    return ['/projects', project, 'repositories', key, 'settings'];
  });
}
