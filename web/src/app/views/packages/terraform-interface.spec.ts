import { TerraformModuleInterface } from '../../api/packages-api';
import { expectAccessible, renderScreen } from '../../testing/screen';
import { CODE_CHAR_REM, TerraformInterface, codeWidth, sourceLines } from './terraform-interface';

/** An object type over lines and a list default, as hclread keeps them: from the expression's first character, the block's indent after. */
const flowLogs = 'object({\n    enabled   = bool\n    retention = number\n  })';
const azs = '["eu-central-1a", "eu-central-1b", "eu-central-1c"]';

const iface: TerraformModuleInterface = {
  inputs: [
    { name: 'azs', type: 'list(string)', default: azs, nullable: true },
    { name: 'flow_logs', type: flowLogs, default: '{ enabled = false, retention = 30 }', nullable: false },
  ],
  outputs: [],
};

describe("A Terraform module's inputs show a type and a default line by line", () => {
  it('R-TF-022 a type over lines keeps its lines and its indent less the indent of the block it stands in', () => {
    expect(sourceLines(flowLogs)).toEqual([
      { lead: '', indent: 0, words: [{ text: 'object({', space: '' }] },
      {
        lead: '  ',
        indent: 2,
        words: [
          { text: 'enabled', space: '   ' },
          { text: '=', space: ' ' },
          { text: 'bool', space: '' },
        ],
      },
      {
        lead: '  ',
        indent: 2,
        words: [
          { text: 'retention', space: ' ' },
          { text: '=', space: ' ' },
          { text: 'number', space: '' },
        ],
      },
      { lead: '', indent: 0, words: [{ text: '})', space: '' }] },
    ]);
    // A blank line stays a line; a tab is two columns.
    expect(sourceLines('<<-EOT\n\t\tone\n\n\t\t  two\n\tEOT').map((l) => [l.lead, l.indent, l.words.map((w) => w.text).join(' ')])).toEqual([
      ['', 0, '<<-EOT'],
      ['\t', 2, 'one'],
      ['', 0, ''],
      ['\t  ', 4, 'two'],
      ['', 0, 'EOT'],
    ]);
  });

  it('R-TF-022 a list default is one line whose words are its strings with their commas, so it wraps only between them', () => {
    const [line, ...more] = sourceLines(azs);
    expect(more).toEqual([]);
    expect(line!.words.map((w) => w.text)).toEqual(['["eu-central-1a",', '"eu-central-1b",', '"eu-central-1c"]']);
  });

  it('R-TF-022 a column of code is as wide as its longest line: a short value keeps 10 rem, a longer one grows, a long one stops at the cap', () => {
    const cap = '30cqi - 2 * var(--quader-space-4)';
    // "list(string)" and "bool": 12 characters and a half are 6.59 rem.
    expect(codeWidth([sourceLines('list(string)'), sourceLines('bool'), []])).toBe('10rem');
    expect(codeWidth([])).toBe('10rem');
    // The object type's longest line, "  retention = number", is 20 characters with its lead: 10.81 rem.
    expect(codeWidth([sourceLines(flowLogs), sourceLines('string')])).toBe(`max(10rem, min(10.81rem, ${cap}))`);
    // "{ enabled = false, retention = 30 }": 35 characters, 18.71 rem.
    expect(codeWidth([sourceLines('{ enabled = false, retention = 30 }')])).toBe(`max(10rem, min(18.71rem, ${cap}))`);
    // The list default, 52 characters on one line, would need 27.67 rem: the cap.
    expect(codeWidth([sourceLines(azs), sourceLines('null')])).toBe(`max(10rem, min(20rem, ${cap}))`);
    expect(CODE_CHAR_REM * 16).toBeCloseTo(8.43, 2);
  });

  it('R-TF-022 R-UI-215 each line of a type is a block with its indent, each word a box of its own, and the text reads as the source', async () => {
    const r = await renderScreen(TerraformInterface, { inputs: { iface } });
    const rows = [...r.root.querySelectorAll('[data-testid="tfiface-inputs"] tbody tr')];
    const lines = (row: Element, column: number) =>
      [...row.children[column]!.querySelectorAll<HTMLElement>('code > .tfiface-line')].map((l) => [
        l.style.getPropertyValue('--tfiface-indent'),
        l.textContent,
        [...l.querySelectorAll('.tfiface-word')].map((w) => w.textContent),
      ]);
    expect(lines(rows[1]!, 1)).toEqual([
      ['0', 'object({', ['object({']],
      ['2', '  enabled   = bool', ['enabled', '=', 'bool']],
      ['2', '  retention = number', ['retention', '=', 'number']],
      ['0', '})', ['})']],
    ]);
    expect(lines(rows[0]!, 2)).toEqual([['0', azs, ['["eu-central-1a",', '"eu-central-1b",', '"eu-central-1c"]']]]);
    // The cell holds the value and nothing else: no white space of the template stands in a line.
    expect(rows[1]!.children[2]!.querySelector('code')!.textContent).toBe('{ enabled = false, retention = 30 }');
    await expectAccessible(r.root);
  });
});
