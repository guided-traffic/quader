import { hubId, hubKind, isDataset, rowsText } from './model-commit';

describe("A Hugging Face dataset is told from a model by its name, and its rows are words (formats/huggingface.md R-HF-049)", () => {
  it('R-HF-049 a package of the format whose name begins with datasets/ is a dataset, named to a client by its Hub ID with the kind dataset', () => {
    expect(isDataset('huggingface', 'datasets/acme/tickets')).toBe(true);
    expect(isDataset('huggingface', 'acme/tickets')).toBe(false);
    expect(isDataset('npm', 'datasets/acme/tickets')).toBe(false);
    expect(isDataset('huggingface', null)).toBe(false);
    expect(hubId('huggingface', 'datasets/acme/tickets')).toBe('acme/tickets');
    expect(hubId('huggingface', 'acme/tiny-llm')).toBe('acme/tiny-llm');
    expect(hubKind('huggingface', 'datasets/acme/tickets')).toBe('dataset');
    expect(hubKind('huggingface', 'acme/tiny-llm')).toBeNull();
  });

  it("R-HF-049 the Hub's size category is a range of rows in the reader's short numbers; a value outside the set is none", () => {
    expect(rowsText('n<1K')).toBe('fewer than 1K');
    expect(rowsText('10K<n<100K')).toBe('10K\u2013100K');
    expect(rowsText('100B<n<1T')).toBe('100B\u20131T');
    expect(rowsText('n>1T')).toBe('more than 1T');
    for (const v of ['other', '10K<n<1K', 'n<1X', '', 3, null]) expect(rowsText(v)).toBeNull();
  });
});
