import { sentenceParts, sentenceText, typedName } from './sentence';

describe('A sentence with typed names (R-UI-214)', () => {
  it('R-UI-214 finds each typed name again after a sentence is built of sentences, and drops the marks of a name inside a name', () => {
    const inner = `the group ${typedName('contractors')}`;
    const sentence = `Applies: the rule for ${inner} at ${typedName(`web/${typedName('npm')}`)}.`;
    expect(sentenceParts(sentence)).toEqual([
      { text: 'Applies: the rule for the group ', name: false },
      { text: 'contractors', name: true },
      { text: ' at ', name: false },
      { text: 'web/npm', name: true },
      { text: '.', name: false },
    ]);
    expect(sentenceText(sentence)).toBe('Applies: the rule for the group contractors at web/npm.');
    expect(sentenceParts('No name here.')).toEqual([{ text: 'No name here.', name: false }]);
  });
});
