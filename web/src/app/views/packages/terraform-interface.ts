import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TerraformModuleInterface } from '../../api/packages-api';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { NoValue } from '../../shared/ui/no-value';
import { formatCount } from '../../shared/format-count';
import { Count, CountPill } from '../../shared/ui/figure';

/**
 * The inputs and outputs of a Terraform module's directory (formats/terraform.md R-TF-022, Q-TF-90): what its .tf files declare, read
 * when the version was stored and never evaluated. An input's type and default stand as the source writes them; a required input (no
 * default) and a sensitive one are marked; the constraint of required_version stands above the tables. A file the reader skipped is named
 * with its reason. The tables grow the page and never scroll by themselves (R-UI-215).
 */
@Component({
  selector: 'quader-terraform-interface',
  imports: [CountPill, DataTable, NoValue],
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
  // a strip at 1024 px. The type and the default are as wide as their longest line up to a cap (codeWidth) and wrap in it, line by line.
  protected readonly inputColumns = computed((): readonly TableColumn[] => [
    { id: 'name', label: $localize`:@@tfiface.col.name:Name`, prefer: true },
    { id: 'type', label: $localize`:@@tfiface.col.type:Type`, width: codeWidth(this.inputs().map((v) => v.typeLines)) },
    { id: 'default', label: $localize`:@@tfiface.col.default:Default`, width: codeWidth(this.inputs().map((v) => v.defaultLines)) },
  ]);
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

  /** What the number beside **Inputs** counts (R-UI-300). */
  protected inputsCount(n: number): Count {
    return { value: n, tip: n === 1 ? $localize`:@@tfiface.inputs-count-one:1\u00a0input this module takes` : $localize`:@@tfiface.inputs-count:${formatCount(n)}:count:\u00a0inputs this module takes` };
  }

  /** What the number beside **Outputs** counts (R-UI-300). */
  protected outputsCount(n: number): Count {
    return { value: n, tip: n === 1 ? $localize`:@@tfiface.outputs-count-one:1\u00a0output this module gives` : $localize`:@@tfiface.outputs-count:${formatCount(n)}:count:\u00a0outputs this module gives` };
  }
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

/**
 * The width of one character of a cell's code, in rem: 0.602 em of the cells' 0.875 rem, 8.43 px, measured once on 2026-12-16 in the
 * renders' Chromium 156, where `ui-monospace` is Menlo (the generic `monospace` measured 0.600 em). The header cell that carries a
 * column's width is set in the text's font, so the width cannot be written in the code's `ch`.
 */
export const CODE_CHAR_REM = 0.527;

/** A line's width in characters: its lead and its words with the white space between them, the white space after the last left out. */
const lineColumns = (l: SourceLine): number =>
  l.words.reduce((n, w, i) => n + w.text.length + (i < l.words.length - 1 ? w.space.length : 0), l.indent);

/**
 * The width of a column of code (Type, Default; R-TF-022), a field as wide as its expected input: the column's longest line and half a
 * character, from 10 rem, which holds the header in either language, up to 20 rem and never past 30 % of the list less the cell's padding
 * of 16 px on each side, so the name and the description keep at least 40 % of the list beside two full columns. A short value keeps
 * 10 rem; a line longer than the column wraps in it (sourceLines).
 */
export function codeWidth(values: readonly (readonly SourceLine[])[]): string {
  const longest = values.reduce((n, lines) => lines.reduce((m, l) => Math.max(m, lineColumns(l)), n), 0);
  const rem = Math.ceil((longest + 0.5) * CODE_CHAR_REM * 100) / 100;
  if (rem <= 10) return '10rem';
  return `max(10rem, min(${Math.min(rem, 20)}rem, 30cqi - 2 * var(--quader-space-4)))`;
}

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
