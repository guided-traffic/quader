import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, checksumsOf } from '../../shared/ui/hash-details';
import { TerraformPlatform } from './version-metadata';

/**
 * The platforms of a Terraform provider version on the tab **Details** of its page (formats/terraform.md R-TF-013): each platform with its
 * zip, and the two hashes `.terraform.lock.hcl` records of it, `zh:` and `h1:`, behind the checksums button at the end of the zip's name,
 * each whole with its copy action (R-UI-283, Q-UI-1959), so that a lock file can be compared with what the repository holds. Its heading
 * stands in the page's template, where the tab's headings take their size and their room.
 */
@Component({
  selector: 'quader-terraform-platforms',
  imports: [DataTable, HashDetails],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <quader-data-table [caption]="caption" [columns]="columns" [empty]="platforms().length === 0" data-testid="terraform-platforms">
      @for (p of platforms(); track p.platform) {
        <tr>
          <th scope="row" translate="no">{{ p.platform }}</th>
          <td class="wrap-name">
            <span translate="no">{{ p.file }}</span>
            @if (hashes(p).length > 0) {
              <quader-hash-details [hashes]="hashes(p)" [label]="label(p)" />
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
    /* The button follows the zip's name on its last line (R-UI-175). */
    quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
  `,
})
export class TerraformPlatforms {
  readonly platforms = input.required<readonly TerraformPlatform[]>();

  protected readonly caption = $localize`:@@pkg.meta.terraform-platforms.caption:Platforms of this provider version`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'platform', label: $localize`:@@pkg.meta.terraform-col.platform:Platform` },
    { id: 'file', label: $localize`:@@pkg.meta.terraform-col.file:File`, prefer: true },
  ];

  /** The hashes a lock file records of the platform's zip, in the order `terraform providers lock` writes them. */
  protected hashes(p: TerraformPlatform): readonly HashFact[] {
    const out: HashFact[] = [];
    if (p.zh) out.push({ label: 'zh:', value: p.zh, copyLabel: $localize`:@@pkg.meta.terraform-copy-zh:Copy zh: hash` });
    if (p.h1) out.push({ label: 'h1:', value: p.h1, copyLabel: $localize`:@@pkg.meta.terraform-copy-h1:Copy h1: hash` });
    return out;
  }

  protected label(p: TerraformPlatform): string {
    return checksumsOf(p.file);
  }
}
