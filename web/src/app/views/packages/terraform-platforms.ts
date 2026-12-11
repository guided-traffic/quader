import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { CopyButton } from '../../shared/copy-button';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { NoValue } from '../../shared/ui/no-value';
import { TerraformPlatform, shortDigest } from './version-metadata';

/**
 * The platforms of a Terraform provider version on the tab **Details** of its page (formats/terraform.md R-TF-013): each platform with its
 * zip and the two hashes `.terraform.lock.hcl` records of it, `zh:` and `h1:`, each shortened to what tells two apart, whole as its title
 * and on its copy button (R-UI-175), so that a lock file can be compared with what the repository holds. Its heading stands in the page's
 * template, where the tab's headings take their size and their room.
 */
@Component({
  selector: 'quader-terraform-platforms',
  imports: [CopyButton, DataTable, NoValue],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <quader-data-table [caption]="caption" [columns]="columns" [empty]="platforms().length === 0" data-testid="terraform-platforms">
      @for (p of platforms(); track p.platform) {
        <tr>
          <th scope="row" translate="no">{{ p.platform }}</th>
          <td class="wrap-name" translate="no">{{ p.file }}</td>
          <td>
            @if (p.zh) {
              <span class="hash"
                ><code translate="no" [attr.title]="p.zh">{{ short(p.zh) }}</code><quader-copy-button [value]="p.zh" [label]="copyZh"
              /></span>
            } @else {
              <quader-no-value />
            }
          </td>
          <td>
            @if (p.h1) {
              <span class="hash"
                ><code translate="no" [attr.title]="p.h1">{{ short(p.h1) }}</code><quader-copy-button [value]="p.h1" [label]="copyH1"
              /></span>
            } @else {
              <quader-no-value />
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    :host {
      display: block;
    }
    .hash {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      white-space: nowrap;
    }
  `,
})
export class TerraformPlatforms {
  readonly platforms = input.required<readonly TerraformPlatform[]>();

  protected readonly short = shortDigest;
  protected readonly caption = $localize`:@@pkg.meta.terraform-platforms.caption:Platforms of this provider version`;
  protected readonly copyZh = $localize`:@@pkg.meta.terraform-copy-zh:Copy zh: hash`;
  protected readonly copyH1 = $localize`:@@pkg.meta.terraform-copy-h1:Copy h1: hash`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'platform', label: $localize`:@@pkg.meta.terraform-col.platform:Platform` },
    { id: 'file', label: $localize`:@@pkg.meta.terraform-col.file:File`, prefer: true },
    { id: 'zh', label: 'zh:' },
    { id: 'h1', label: 'h1:' },
  ];
}
