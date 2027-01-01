import { clearTranslations, loadTranslations } from '@angular/localize';
import { germanTranslations } from '../testing/german';
import { SERVED_FORMAT_NAMES } from './format-names.fixture';
import { sentenceText } from '../shared/sentence';
import {
  formatDisplayName,
  formatRepositoriesHeading,
  formatSettingsHeading,
  namespaceDescription,
  namespacePublishingIntro,
  newRepositoryHeading,
  newSetHeading,
} from './format-names';

/**
 * Each format's name where it stands before a noun in a title, in English and in German (Q-UI-2513, Q-UI-2573): the served name, the
 * singular of a plural one. A format the server registers and this table lacks fails the test, so a new format's titles are read once.
 */
const BEFORE_NOUN: Readonly<Record<string, readonly [en: string, de: string]>> = {
  ansible: ['Ansible Galaxy', 'Ansible Galaxy'],
  apk: ['Alpine (apk)', 'Alpine (apk)'],
  cargo: ['Cargo', 'Cargo'],
  clamav: ['ClamAV definition', 'ClamAV-Definitions'],
  composer: ['Composer', 'Composer'],
  conan: ['Conan', 'Conan'],
  conda: ['Conda', 'Conda'],
  cran: ['CRAN', 'CRAN'],
  deb: ['Debian (APT)', 'Debian (APT)'],
  go: ['Go', 'Go'],
  helm: ['Helm', 'Helm'],
  hex: ['Hex', 'Hex'],
  huggingface: ['Hugging Face', 'Hugging Face'],
  maven: ['Maven', 'Maven'],
  npm: ['npm', 'npm'],
  nuget: ['NuGet', 'NuGet'],
  oci: ['OCI (Docker)', 'OCI (Docker)'],
  ollama: ['Ollama', 'Ollama'],
  pub: ['Dart and Flutter (pub)', 'Dart und Flutter (pub)'],
  pypi: ['PyPI', 'PyPI'],
  rpm: ['RPM (YUM/DNF)', 'RPM (YUM/DNF)'],
  rubygems: ['RubyGems', 'RubyGems'],
  terraform: ['Terraform', 'Terraform'],
  // A no-break space inside the product's name: a title never breaks between "VS" and "Code".
  vsx: ['VS\u00a0Code extension', 'VS\u00a0Code-Erweiterungs'],
};

/**
 * The formats whose German titles name them after the noun (Q-UI-2565): a name of several words or with a parenthesis stays as
 * written, and German joins no such name to a noun by a hyphen ("Neues Dart und Flutter (pub)-Repository" reads as two things).
 */
const AFTER_NOUN_IN_GERMAN: ReadonlySet<string> = new Set(['ansible', 'apk', 'deb', 'huggingface', 'oci', 'pub', 'rpm']);

/** The four titles of a format, as the screens build them from the name the UI shows (withFormatWords). */
function titles(name: string): readonly string[] {
  const label = formatDisplayName(name, SERVED_FORMAT_NAMES[name]);
  return [newRepositoryHeading(name, label), newSetHeading(name, label), formatSettingsHeading(name, label), formatRepositoriesHeading(name, label)];
}

describe('R-UI-272 the titles that name a format', () => {
  it('R-UI-272 every format the server registers has its name before a noun here, and Generic its own titles', () => {
    expect(Object.keys(SERVED_FORMAT_NAMES).filter((f) => f !== 'generic' && !(f in BEFORE_NOUN))).toEqual([]);
    expect(Object.keys(BEFORE_NOUN).filter((f) => !(f in SERVED_FORMAT_NAMES))).toEqual([]);
  });

  it('R-UI-272 in English every title names the thing: "New VS Code extension repository", "New generic repository"', () => {
    for (const [name, [en]] of Object.entries(BEFORE_NOUN)) {
      expect(titles(name), name).toEqual([`New ${en} repository`, `New ${en} repository set`, `${en} settings`, `${en} repositories`]);
    }
    expect(titles('generic')).toEqual(['New generic repository', 'New generic repository set', 'Generic repository settings', 'Generic repositories']);
  });

  it('R-UI-272 in German every title is one compound, the adjective or the name after the noun, never "VS Code extensions-Repository" or "Dart und Flutter (pub)-Repository"', () => {
    loadTranslations(germanTranslations());
    try {
      for (const [name, [, de]] of Object.entries(BEFORE_NOUN)) {
        expect(titles(name), name).toEqual(
          AFTER_NOUN_IN_GERMAN.has(name)
            ? [`Neues Repository für ${de}`, `Neues Repository-Set für ${de}`, `Einstellungen für ${de}`, `Repositories für ${de}`]
            : [`Neues ${de}-Repository`, `Neues ${de}-Repository-Set`, `${de}-Einstellungen`, `${de}-Repositories`],
        );
      }
      expect(titles('pub')).toEqual([
        'Neues Repository für Dart und Flutter (pub)',
        'Neues Repository-Set für Dart und Flutter (pub)',
        'Einstellungen für Dart und Flutter (pub)',
        'Repositories für Dart und Flutter (pub)',
      ]);
      expect(titles('generic')).toEqual([
        'Neues generisches Repository',
        'Neues generisches Repository-Set',
        'Einstellungen des generischen Repositorys',
        'Generische Repositories',
      ]);
    } finally {
      clearTranslations();
    }
  });

  it('R-UI-220 in German the namespace page names a format of several words after the noun, "Die Pakete für OCI (Docker)", others in the compound', () => {
    loadTranslations(germanTranslations());
    try {
      for (const [name, [, de]] of Object.entries(BEFORE_NOUN)) {
        const label = formatDisplayName(name, SERVED_FORMAT_NAMES[name]);
        const sentences = [
          namespaceDescription(name, label, 'web'),
          namespaceDescription(name, label, null),
          sentenceText(namespacePublishingIntro(name, label, 'acme.')),
        ];
        const [packages, local] = AFTER_NOUN_IN_GERMAN.has(name) ? [`Die Pakete für ${de}`, `lokales Repository für ${de} `] : [`Die ${de}-Pakete`, `lokales ${de}-Repository `];
        expect(sentences, name).toEqual([
          `${packages} des Namens in web, die Sie lesen dürfen.`,
          `${packages} des Namens in allen Projekten, die Sie lesen dürfen.`,
          `Wer in ein ${local}veröffentlichen darf, darf dort ein Paket veröffentlichen, dessen Name mit acme. beginnt. Claims entscheiden, aus welchem Repository ein virtuelles Repository einen solchen Namen liefert.`,
        ]);
      }
    } finally {
      clearTranslations();
    }
  });

  it('R-UI-220 in English the namespace page names the format before the noun, the same sentence for every name', () => {
    expect(namespaceDescription('oci', 'OCI (Docker)', null)).toBe('The OCI (Docker) packages of the name in every project that you may read.');
    expect(namespaceDescription('vsx', formatDisplayName('vsx', null), 'web')).toBe('The VS\u00a0Code extension packages of the name in web that you may read.');
    expect(sentenceText(namespacePublishingIntro('ansible', 'Ansible Galaxy', 'acme.'))).toBe(
      'Whoever may publish into a local Ansible Galaxy repository may publish a package whose name starts with acme. there. Claims decide which repository a virtual repository serves such a name from.',
    );
  });
});
