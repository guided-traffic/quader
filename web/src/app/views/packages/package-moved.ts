import { ChangeDetectionStrategy, Component, computed, inject, input, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PackageReads } from '../../api/package-reads';
import { packageCommands } from '../../features/packages/package-links';
import { readAgainWhileFailed, valueOf } from '../../shared/paged-resource';
import { heldNames } from './version-metadata';

/** Where a package went: a relocated Maven artifact, a model or dataset its upstream renamed. */
export interface Moved {
  /** The package's name to look up; null where there is none beside its own (a Maven move of the version alone). */
  readonly name: string | null;
  /** The new place as the page writes it: a Maven artifact's coordinates, a model's Hub ID; '' where there is a message alone. */
  readonly coordinates: string;
  /** The publisher's own message, '' for none. */
  readonly message: string;
}

/**
 * Where a package under another name went (formats/maven.md R-MVN-021, Q-MVN-13650; formats/huggingface.md R-HF-014): the new name, a
 * link to its page where the project holds it in a repository the reader may read, and the publisher's message. For a renamed model or
 * dataset only the remotes that tell of the rename count (`repositories`): a package of that name elsewhere is not the renamed one. The
 * package list is asked for the new name; a package nobody holds and one the reader may not read are both text, as while the list has not
 * answered.
 */
@Component({
  selector: 'quader-package-moved',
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
export class PackageMoved {
  private readonly api = inject(PackageReads);

  readonly format = input.required<string>();
  readonly moved = input.required<Moved>();
  /** The project whose page shows the version: the link stays in it. */
  readonly project = input.required<string>();
  /** The qualified names of the repositories whose package the link may name; undefined for any of the project's, none for no link. */
  readonly repositories = input<readonly string[]>();

  private readonly found = resource({
    params: () => {
      const name = this.moved().name;
      const repositories = this.repositories();
      return name === null || repositories?.length === 0 ? undefined : { format: this.format(), name, project: this.project(), repositories };
    },
    loader: async ({ params }) => {
      const { format, name, project, repositories } = params;
      const page = await this.api.list({ format: [format], project, name: [name], ...(repositories ? { repository: [...repositories] } : {}) })(null, 1);
      return heldNames(params.format, [params.name], page.items).has(params.name);
    },
  });
  protected readonly held = computed(() => valueOf(this.found) === true);
  protected readonly link = computed(() => packageCommands(this.project(), this.format(), this.moved().name ?? ''));

  constructor() {
    readAgainWhileFailed(this.found);
  }
}
