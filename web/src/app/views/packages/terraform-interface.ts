import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TerraformModuleInterface } from '../../api/packages-api';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { NoValue } from '../../shared/ui/no-value';

/**
 * The inputs and outputs of a Terraform module's directory (formats/terraform.md R-TF-022, Q-TF-90): what its .tf files declare, read
 * when the version was stored and never evaluated. An input's type and default stand as the source writes them; a required input (no
 * default) and a sensitive one are marked; the constraint of required_version stands above the tables. A file the reader skipped is named
 * with its reason. The tables grow the page and never scroll by themselves (R-UI-215).
 */
@Component({
  selector: 'quader-terraform-interface',
  imports: [DataTable, NoValue],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './terraform-interface.html',
  styleUrl: './terraform-interface.scss',
})
export class TerraformInterface {
  readonly iface = input.required<TerraformModuleInterface>();

  protected readonly required = computed(() => (this.iface().requiredVersions ?? []).join(', '));

  protected readonly inputsCaption = $localize`:@@tfiface.inputs.caption:Inputs of this module`;
  protected readonly outputsCaption = $localize`:@@tfiface.outputs.caption:Outputs of this module`;
  protected readonly noInputs = $localize`:@@tfiface.inputs.none:The module declares no input.`;
  protected readonly noOutputs = $localize`:@@tfiface.outputs.none:The module declares no output.`;
  // An input's description stands under its name, which takes the row's room: three columns of code and a fourth of prose left the prose
  // a strip at 1024 px. The type and the default keep a declared width and wrap in it.
  protected readonly inputColumns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@tfiface.col.name:Name`, prefer: true },
    { id: 'type', label: $localize`:@@tfiface.col.type:Type`, width: '10rem' },
    { id: 'default', label: $localize`:@@tfiface.col.default:Default`, width: '12rem' },
  ];
  // A name with its badge keeps the room of one line beside the description.
  protected readonly outputColumns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@tfiface.col.name:Name`, width: '16rem' },
    { id: 'description', label: $localize`:@@tfiface.col.description:Description`, prefer: true },
  ];
}
