import { Component, computed, inject, input, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PackageReadme, TerraformModuleView, TerraformModuleViewHead, TerraformModuleViewKind } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Loading } from '../../shared/ui/loading';
import { PackageReadmeView } from './package-readme';
import { TerraformInterface } from './terraform-interface';

/**
 * The tab Submodules or Examples of a Terraform module version (R-TF-022): the views of one kind that `metadata.moduleDocs` names, or one of
 * them. A view is the directory `modules/<name>` or `examples/<name>` of the module's archive; a client addresses a submodule by the
 * path `//modules/<name>` after the module's source, and the list and the view show that path. The open view is the query parameter
 * `doc` (`modules/<name>`), so a link, a reload and the back button open it again; a `doc` that names no view of the tab shows the list.
 * Its README is one call of `getTerraformModuleView`, bound the way the version's README is, with the inputs and outputs its .tf files
 * declare below it (Q-TF-90). The list grows the page and never scrolls by itself (R-UI-215).
 */
@Component({
  selector: 'quader-terraform-module-views',
  imports: [ErrorNotice, Loading, PackageReadmeView, RouterLink, TerraformInterface],
  templateUrl: './terraform-module-views.html',
  styleUrl: './terraform-module-views.scss',
})
export class TerraformModuleViews {
  private readonly api = inject(PackageReads);

  readonly packageId = input.required<string>();
  readonly version = input.required<string>();
  /** The kind the tab shows: `modules` for the tab Submodules, `examples` for the tab Examples. */
  readonly kind = input.required<TerraformModuleViewKind>();
  /** The views of `metadata.moduleDocs`, of every kind; the tab shows those of its own. */
  readonly views = input.required<readonly TerraformModuleViewHead[]>();
  /** The open view, `<kind>/<name>`; absent for the list. */
  readonly doc = input<string | undefined>();

  protected readonly shown = computed(() => this.views().filter((v) => v.path.startsWith(`${this.kind()}/`)));

  /** The view the address names, if the tab lists it. */
  protected readonly open = computed(() => this.shown().find((v) => v.path === this.doc()) ?? null);

  protected readonly view = resource({
    params: () => {
      const o = this.open();
      return o ? { id: this.packageId(), version: this.version(), kind: this.kind(), name: o.name } : undefined;
    },
    loader: ({ params }) => this.api.moduleView(params.id, params.version, params.kind, params.name),
  });
  protected readonly viewValue = computed(() => valueOf(this.view) ?? null);
  /** The view's failure, kept while its notice reads it again (R-UI-216). */
  protected readonly viewFailure = failureOf(this.view);

  /** Whether the view's README opens with a heading of its own, as a module's README does ("# vpc"): then the header repeats no name. */
  protected readonly opensWithHeading = computed(() => /^\s*<h[12][\s>]/i.test(this.viewValue()?.html ?? ''));

  /** The link back to the list. */
  protected readonly allLabel = computed(() =>
    this.kind() === 'modules' ? $localize`:@@tfviews.all.modules:All submodules` : $localize`:@@tfviews.all.examples:All examples`,
  );
  protected readonly kindLabel = computed(() =>
    this.kind() === 'modules' ? $localize`:@@tfviews.kind.module:Submodule` : $localize`:@@tfviews.kind.example:Example`,
  );

  /** The path a client writes after the module's source. */
  protected source(v: { path: string }): string {
    return `//${v.path}`;
  }

  /** The view's README as the README component draws it. */
  protected asReadme(v: TerraformModuleView): PackageReadme {
    return { contentType: 'text/markdown', html: v.html, truncated: v.truncated, externalImagesBlocked: v.externalImagesBlocked };
  }
}
