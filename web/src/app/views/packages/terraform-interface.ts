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
  // a strip at 1024 px. The type and the default keep a declared width and wrap in it, line by line (sourceLines).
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

  /** Each input with its type and its default in lines (sourceLines). */
  protected readonly inputs = computed(() =>
    this.iface().inputs.map((v) => ({
      ...v,
      typeLines: v.type ? sourceLines(v.type) : [],
      defaultLines: v.default === undefined ? [] : sourceLines(v.default),
    })),
  );
}

/** A line of an input's type or default as the source writes it (R-TF-022). */
export interface SourceLine {
  /** The white space the line starts with, kept for a copy of the value. */
  readonly lead: string;
  /** The width of the lead in columns, a tab two: the line's wrapped rows stand two columns further in. */
  readonly indent: number;
  /** The line's words, each with the white space after it. */
  readonly words: readonly { readonly text: string; readonly space: string }[];
}

const LEAD = /^[ \t]*/;

const columns = (lead: string): number => [...lead].reduce((n, c) => n + (c === '\t' ? 2 : 1), 0);

/**
 * A type or a default in its lines and words. The reader keeps the expression's text from its first character (hclread's `source`): the
 * first line starts at column 0 and every other carries the indent of the block it stands in, which is taken off as the lines have it in
 * common, so `object({` / `    enabled = bool` / `  })` stands as `object({` / `  enabled = bool` / `})`. A blank line is kept.
 */
export function sourceLines(text: string): SourceLine[] {
  const lines = text.split(/\r?\n/);
  const rest = lines.slice(1).filter((l) => l.trim() !== '');
  const common = rest.length === 0 ? 0 : Math.min(...rest.map((l) => LEAD.exec(l)![0].length));
  return lines.map((raw, i) => {
    const line = i === 0 ? raw : raw.slice(Math.min(common, LEAD.exec(raw)![0].length));
    const lead = LEAD.exec(line)![0];
    const words = [...line.slice(lead.length).matchAll(/(\S+)(\s*)/g)].map((m) => ({ text: m[1]!, space: m[2]! }));
    return { lead, indent: columns(lead), words };
  });
}
