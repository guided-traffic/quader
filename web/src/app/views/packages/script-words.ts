import { PackageVersion } from '../../api/packages-api';

/** What a format says of the scripts its package files carry (R-UI-221): everything on `<quader-package-scripts>` that is not the same for all. */
export interface ScriptWords {
  /** The kind of `runs` the scripts' names stand in. */
  readonly run: NonNullable<PackageVersion['runs']>[number]['kind'];
  /** What the format calls a script, before its name. */
  readonly heading: string;
  /** When a script runs, in a few words under its name; '' for a name without a sentence. */
  readonly when: (name: string) => string;
  /** What the choice between the version's package files is called. */
  readonly files: string;
  /** What follows the name of an entry that is no regular file. */
  readonly notFile: string;
  /** One package file of several, by its label, without a script. */
  readonly none: (label: string) => string;
  readonly loading: string;
}

function debWhen(name: string): string {
  switch (name) {
    case 'config':
      return $localize`:@@deb.scripts.when.config:before the installation, to ask questions`;
    case 'preinst':
      return $localize`:@@deb.scripts.when.preinst:before the files are unpacked`;
    case 'postinst':
      return $localize`:@@deb.scripts.when.postinst:after the files are unpacked`;
    case 'prerm':
      return $localize`:@@deb.scripts.when.prerm:before the package is removed`;
    case 'postrm':
      return $localize`:@@deb.scripts.when.postrm:after the package is removed`;
  }
  return '';
}

/** The words of each format whose scripts Quader keeps. */
const WORDS: Readonly<Record<string, () => ScriptWords>> = {
  // formats/debian.md R-DEB-3980
  deb: () => ({
    run: 'maintainer-scripts',
    heading: $localize`:@@deb.scripts.heading:Maintainer script`,
    when: debWhen,
    files: $localize`:@@deb.scripts.architecture:Maintainer scripts for the architecture`,
    notFile: $localize`:@@deb.scripts.not-file:is not a regular file in the package's control archive.`,
    none: (label) => $localize`:@@deb.scripts.none:The file for ${label}:label: has no maintainer script.`,
    loading: $localize`:@@deb.scripts.loading:Loading the maintainer scripts.`,
  }),
};

/** The words of a format, null for one whose package files carry no scripts Quader keeps. */
export function scriptWords(format: string): ScriptWords | null {
  return Object.hasOwn(WORDS, format) ? WORDS[format]!() : null;
}
