import { copyRefusals, refusalText } from './copy-model';

// The copy dialog's sentences of a refused item (storage.md R-STOR-019, Q-UI-2090): the record is typed over the API's list CopyCode
// (generated from api/openapi.yaml), so a missing or an unknown code fails the build; here, that each code says something of its own.
// Pure functions, milliseconds.

describe('The copy dialog\'s refusals (R-STOR-019)', () => {
  it('R-STOR-019 every code of the API\'s list has a sentence of its own, never the general one', () => {
    const said = copyRefusals();
    const general = refusalText('a code outside the list');
    expect(general).toBe('The target refused it.');
    const sentences = Object.values(said);
    expect(Object.keys(said).length).toBeGreaterThanOrEqual(40);
    for (const [code, sentence] of Object.entries(said)) {
      expect(sentence, code).not.toBe('');
      expect(sentence, code).not.toBe(general);
      expect(refusalText(code), code).toBe(sentence);
    }
    expect(new Set(sentences).size).toBe(sentences.length);
  });

  it('R-STOR-019 a move that leaves what another tag uses in the source says why, per unit and per item', () => {
    expect(refusalText('kept_in_source')).toBe('Another version in the source still uses it, so the move copied it and left it there too.');
    expect(refusalText('oci_referenced')).toBe('Another image in the source still uses it, so the move cannot take it out of the source.');
    expect(refusalText('ollama_referenced')).toBe('Another model in the source still uses it, so the move cannot take it out of the source.');
  });

  it('R-STOR-019 Ollama\'s and Terraform\'s refusals say what happened', () => {
    expect(refusalText('ollama_not_cached')).toBe("The source's cache does not hold every part of the model; pull it through the remote first.");
    // Terraform refuses a copy with copy_not_supported and conflict, each with its sentence.
    expect(refusalText('copy_not_supported')).toBe('Its format does not copy it between these two repositories.');
    expect(refusalText('conflict')).toBe('It conflicts with what the source or the target holds.');
    expect(refusalText(undefined)).toBe('The target refused it.');
    expect(refusalText('constructor')).toBe('The target refused it.');
  });
});
