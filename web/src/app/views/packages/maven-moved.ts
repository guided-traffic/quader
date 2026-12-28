import { ChangeDetectionStrategy, Component, computed, inject, input, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PackageReads } from '../../api/package-reads';
import { packageCommands } from '../../features/packages/package-links';
import { readAgainWhileFailed, valueOf } from '../../shared/paged-resource';
import type { MavenRelocation } from './maven-facts';
import { heldNames } from './version-metadata';

/**
 * Where a relocated Maven artifact went (formats/maven.md R-MVN-021, Q-MVN-13650): the new coordinates, a link to the artifact's page
 * where the project holds it in a repository the reader may read, and the POM's message. The package list is asked for the new name; an
 * artifact nobody holds and one the reader may not read are both text, as while the list has not answered.
 */
@Component({
  selector: 'quader-maven-moved',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    @if (moved().coordinates !== '') {
      @if (held()) {
        <a [routerLink]="link()" translate="no">{{ moved().coordinates }}</a>
      } @else {
        <span translate="no">{{ moved().coordinates }}</span>
      }
    }
    @if (moved().message !== '') {
      <span class="message" translate="no">{{ moved().message }}</span>
    }
  `,
  styles: `
    :host {
      overflow-wrap: anywhere;
    }
    .message {
      display: block;
    }
  `,
})
export class MavenMoved {
  private readonly api = inject(PackageReads);

  readonly moved = input.required<MavenRelocation>();
  /** The project whose page shows the version: the link stays in it. */
  readonly project = input.required<string>();

  private readonly found = resource({
    params: () => {
      const name = this.moved().name;
      return name === null ? undefined : { name, project: this.project() };
    },
    loader: async ({ params }) => {
      const page = await this.api.list({ format: ['maven'], project: params.project, name: [params.name] })(null, 1);
      return heldNames('maven', [params.name], page.items).has(params.name);
    },
  });
  protected readonly held = computed(() => valueOf(this.found) === true);
  protected readonly link = computed(() => packageCommands(this.project(), 'maven', this.moved().name ?? ''));

  constructor() {
    readAgainWhileFailed(this.found);
  }
}
