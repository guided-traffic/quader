/*
 * The built-in limit profiles and the notes of the built-in rules in the reader's language (R-LIM-031, R-UI-178, R-UI-179). The installation stores each built-in profile with an
 * English name and description, and an administrator may rewrite both. While the stored text is the shipped one, a screen says the
 * profile's words in the reader's language; once an administrator changed it, the stored text as written. The shipped texts are those
 * of migrations 00081 and 00147: a change of one changes this table in the same change. A profile is known by its key, which no
 * administrator's profile can take from a built-in one, so the API needs no flag for an unchanged text. A rule is known as built-in by
 * the API's own flag, and its note by its text: those of the two migrations, which a new Bastion's rules get too.
 */

interface Shipped {
  name: string;
  description: string;
  local(): { name: string; description: string };
}

const SHIPPED: Readonly<Record<string, Shipped>> = {
  unlimited: {
    name: 'Unlimited',
    description: 'No limit on any figure.',
    local: () => ({
      name: $localize`:@@limits.builtin.unlimited.name:Unlimited`,
      description: $localize`:@@limits.builtin.unlimited.description:No limit on any figure.`,
    }),
  },
  standard: {
    name: 'Standard',
    description: 'Signed-in users without a rule of their own.',
    local: () => ({
      name: $localize`:@@limits.builtin.standard.name:Standard`,
      description: $localize`:@@limits.builtin.standard.description:Signed-in users without a rule of their own.`,
    }),
  },
  technical: {
    name: 'Technical',
    description: 'Technical tokens and CI projects without a rule of their own.',
    local: () => ({
      name: $localize`:@@limits.builtin.technical.name:Technical`,
      description: $localize`:@@limits.builtin.technical.description:Technical tokens and CI projects without a rule of their own.`,
    }),
  },
  restricted: {
    name: 'Restricted',
    description: 'A narrow budget for callers that need little.',
    local: () => ({
      name: $localize`:@@limits.builtin.restricted.name:Restricted`,
      description: $localize`:@@limits.builtin.restricted.description:A narrow budget for callers that need little.`,
    }),
  },
  anonymous: {
    name: 'Anonymous',
    description: 'Callers without a credential, per address.',
    local: () => ({
      name: $localize`:@@limits.builtin.anonymous.name:Anonymous`,
      description: $localize`:@@limits.builtin.anonymous.description:Callers without a credential, per address.`,
    }),
  },
  'bastion-anonymous': {
    name: 'Bastion: anonymous',
    description: 'Callers without a credential at a Bastion that faces the internet, per address.',
    local: () => ({
      name: $localize`:@@limits.builtin.bastion-anonymous.name:Bastion: anonymous`,
      description: $localize`:@@limits.builtin.bastion-anonymous.description:Callers without a credential at a Bastion that faces the internet, per address.`,
    }),
  },
  'bastion-signed-in': {
    name: 'Bastion: signed-in',
    description: 'Signed-in callers at a Bastion that faces the internet.',
    local: () => ({
      name: $localize`:@@limits.builtin.bastion-signed-in.name:Bastion: signed-in`,
      description: $localize`:@@limits.builtin.bastion-signed-in.description:Signed-in callers at a Bastion that faces the internet.`,
    }),
  },
};

/** The name a screen shows for the profile of key whose stored name is stored. */
export function profileName(key: string, stored: string): string {
  const s = SHIPPED[key];
  return s && stored === s.name ? s.local().name : stored;
}

/**
 * The name of `profileName` as a part of a sentence: a built-in profile's unchanged name is the screen's word, any other a name a
 * person typed, wrapped by `typed` for `quader-sentence` (R-UI-214, Q-UI-1901).
 */
export function profileNameIn(key: string, stored: string, typed: (name: string) => string): string {
  const s = SHIPPED[key];
  return s && stored === s.name ? s.local().name : typed(stored);
}

/** The description a screen shows for the profile of key whose stored description is stored. */
export function profileDescription(key: string, stored: string): string {
  const s = SHIPPED[key];
  return s && stored === s.description ? s.local().description : stored;
}

/** The notes the built-in rules are stored with. */
const SHIPPED_NOTES: Readonly<Record<string, () => string>> = {
  'Administrators are unlimited.': () => $localize`:@@limits.builtin.note.administrators-unlimited:Administrators are unlimited.`,
  'Administrators.': () => $localize`:@@limits.builtin.note.administrators:Administrators.`,
  'Signed-in users.': () => $localize`:@@limits.builtin.note.users:Signed-in users.`,
  'Technical tokens.': () => $localize`:@@limits.builtin.note.technical-tokens:Technical tokens.`,
  'CI projects.': () => $localize`:@@limits.builtin.note.ci:CI projects.`,
  'Callers without a credential.': () => $localize`:@@limits.builtin.note.anonymous:Callers without a credential.`,
};

/**
 * The note a screen shows for a rule, and whether a person wrote it: a built-in rule's shipped note is the screen's own words. A note the
 * reader is not told (null) shows as none.
 */
export function ruleNote(rule: { builtin: boolean; note: string | null }): { text: string; written: boolean } {
  const shipped = rule.builtin && rule.note !== null && Object.hasOwn(SHIPPED_NOTES, rule.note) ? SHIPPED_NOTES[rule.note] : undefined;
  return shipped ? { text: shipped(), written: false } : { text: rule.note ?? '', written: true };
}

/** The profiles in the order of the names a screen shows, in the reader's language: the API orders them by their stored names. */
export function byShownName<P extends { key: string; name: string }>(profiles: readonly P[], locale: string): P[] {
  const collator = new Intl.Collator(locale);
  return [...profiles].sort((a, b) => collator.compare(profileName(a.key, a.name), profileName(b.key, b.name)));
}
