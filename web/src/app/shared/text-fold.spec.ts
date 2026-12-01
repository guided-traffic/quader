import foldCases from '../../../../internal/textfold/fold.cases.json';
import { textFold } from './text-fold';

/*
 * The browser folds as the server does (ha-and-helm.md R-HA-013, Q-HA-511): the cases of internal/textfold/fold.cases.json, which
 * textfold_test.go holds the Go function to, hold textFold to the same answers.
 */

interface FoldCase {
  readonly in: string;
  readonly fold: string;
  readonly why: string;
}

describe('R-HA-013 textFold', () => {
  const cases = foldCases as FoldCase[];

  it('reads the shared table', () => {
    expect(cases.length).toBeGreaterThanOrEqual(20);
  });

  for (const c of cases) {
    it(`folds ${JSON.stringify(c.in)} as the server does: ${c.why}`, () => {
      expect(textFold(c.in)).toBe(c.fold);
    });
  }

  it('makes a folded text its own fold', () => {
    for (const c of cases) expect(textFold(c.fold)).toBe(c.fold);
  });
});
