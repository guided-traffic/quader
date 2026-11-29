import german from '../../../locale/messages.de.xlf' with { loader: 'text' };
import { byShownName, profileDescription, profileName } from './builtin-profiles';

/** The German target of a unit of messages.de.xlf. */
function target(id: string): string {
  return new RegExp(`<unit id="${id.replace(/[.-]/g, '\\$&')}">[\\s\\S]*?<target>([\\s\\S]*?)</target>`).exec(german)?.[1] ?? '';
}

const SHIPPED: readonly (readonly [key: string, name: string, description: string])[] = [
  ['unlimited', 'Unlimited', 'No limit on any figure.'],
  ['standard', 'Standard', 'Signed-in users without a rule of their own.'],
  ['technical', 'Technical', 'Technical tokens and CI projects without a rule of their own.'],
  ['restricted', 'Restricted', 'A narrow budget for callers that need little.'],
  ['anonymous', 'Anonymous', 'Callers without a credential, per address.'],
  ['bastion-anonymous', 'Bastion: anonymous', 'Callers without a credential at a Bastion that faces the internet, per address.'],
  ['bastion-signed-in', 'Bastion: signed-in', 'Signed-in callers at a Bastion that faces the internet.'],
];

describe('Download limits: the built-in profiles in the reader\'s language (R-UI-178)', () => {
  it('R-UI-178 says a built-in profile\'s unchanged name and description from its key, and the stored text once it was changed', () => {
    for (const [key, name, description] of SHIPPED) {
      // The unit tests run untranslated: the localized text is the English source, which equals the shipped text.
      expect(profileName(key, name)).toBe(name);
      expect(profileDescription(key, description)).toBe(description);
      expect(profileName(key, 'Our CI')).toBe('Our CI');
      expect(profileDescription(key, '')).toBe('');
    }
    expect(profileName('partners', 'Standard')).toBe('Standard');
    const order = byShownName(
      [
        { key: 'zeta', name: 'Zeta' },
        { key: 'technical', name: 'Technical' },
        { key: 'anonymous', name: 'Anonymous' },
        { key: 'ci', name: 'äpfel' },
      ],
      'de',
    );
    expect(order.map((p) => p.key)).toEqual(['anonymous', 'ci', 'technical', 'zeta']);
    expect(profileDescription('partners', 'No limit on any figure.')).toBe('No limit on any figure.');
  });

  it('R-UI-178 every built-in profile has a German name and description of its own', () => {
    for (const [key, name, description] of SHIPPED) {
      const n = target(`limits.builtin.${key}.name`);
      const d = target(`limits.builtin.${key}.description`);
      expect(n, key).not.toBe('');
      expect(d, key).not.toBe('');
      expect(d, key).not.toBe(description);
      if (key !== 'standard') expect(n, key).not.toBe(name); // "Standard" is German too
    }
  });
});
