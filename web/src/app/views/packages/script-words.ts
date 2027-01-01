import { PackageVersion } from '../../api/packages-api';
import { LinkScript, linkScript } from './conda-facts';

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
  /** What is said above a text the package has its installer change before it runs it (`rewritten`); absent where no script has that. */
  readonly rewritten?: string;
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

/** By its first word: a trigger's name says after it what it watches. */
function rpmWhen(name: string): string {
  switch (name.split(' ', 1)[0]) {
    case '%pretrans':
      return $localize`:@@rpm.scripts.when.pretrans:before the transaction that installs the package`;
    case '%pre':
      return $localize`:@@rpm.scripts.when.pre:before the package's files are installed`;
    case '%post':
      return $localize`:@@rpm.scripts.when.post:after the package's files are installed`;
    case '%posttrans':
      return $localize`:@@rpm.scripts.when.posttrans:after the transaction that installs the package`;
    case '%preuntrans':
      return $localize`:@@rpm.scripts.when.preuntrans:before the transaction that removes the package`;
    case '%preun':
      return $localize`:@@rpm.scripts.when.preun:before the package is removed`;
    case '%postun':
      return $localize`:@@rpm.scripts.when.postun:after the package is removed`;
    case '%postuntrans':
      return $localize`:@@rpm.scripts.when.postuntrans:after the transaction that removes the package`;
    case '%verifyscript':
      return $localize`:@@rpm.scripts.when.verifyscript:when rpm verifies the package`;
    case '%triggerprein':
      return $localize`:@@rpm.scripts.when.triggerprein:before a named package is installed`;
    case '%triggerin':
      return $localize`:@@rpm.scripts.when.triggerin:after a named package is installed`;
    case '%triggerun':
      return $localize`:@@rpm.scripts.when.triggerun:before a named package is removed`;
    case '%triggerpostun':
      return $localize`:@@rpm.scripts.when.triggerpostun:after a named package is removed`;
    case '%filetriggerin':
      return $localize`:@@rpm.scripts.when.filetriggerin:after a package installs files below a named folder`;
    case '%filetriggerun':
      return $localize`:@@rpm.scripts.when.filetriggerun:before a package's files below a named folder are removed`;
    case '%filetriggerpostun':
      return $localize`:@@rpm.scripts.when.filetriggerpostun:after a package's files below a named folder are removed`;
    case '%transfiletriggerin':
      return $localize`:@@rpm.scripts.when.transfiletriggerin:after a transaction that installs files below a named folder`;
    case '%transfiletriggerun':
      return $localize`:@@rpm.scripts.when.transfiletriggerun:before a transaction that removes files below a named folder`;
    case '%transfiletriggerpostun':
      return $localize`:@@rpm.scripts.when.transfiletriggerpostun:after a transaction that removes files below a named folder`;
  }
  return '';
}

/** By its first word: the trigger's name says after it which folders it watches. */
function apkWhen(name: string): string {
  switch (name.split(' ', 1)[0]) {
    case 'pre-install':
      return $localize`:@@apk.scripts.when.pre-install:before the package's files are installed`;
    case 'post-install':
      return $localize`:@@apk.scripts.when.post-install:after the package's files are installed`;
    case 'pre-upgrade':
      return $localize`:@@apk.scripts.when.pre-upgrade:before the package is upgraded`;
    case 'post-upgrade':
      return $localize`:@@apk.scripts.when.post-upgrade:after the package is upgraded`;
    case 'pre-deinstall':
      return $localize`:@@apk.scripts.when.pre-deinstall:before the package is removed`;
    case 'post-deinstall':
      return $localize`:@@apk.scripts.when.post-deinstall:after the package is removed`;
    case 'trigger':
      return $localize`:@@apk.scripts.when.trigger:after a package changes a named folder`;
  }
  return '';
}

/**
 * By the path, `<folder>/.<package>-<action>.sh`, `.bat` on Windows (formats/conda.md R-CONDA-11570): a script named for another package runs
 * for that one. `own` is the package the page is about.
 */
function condaWhen(path: string, own: string): string {
  const s = linkScript(path);
  if (!s) return '';
  if (s.package.toLowerCase() !== own.toLowerCase()) return condaWhenOther(s);
  switch (`${s.action}${s.windows ? '.bat' : ''}`) {
    case 'pre-link':
      return $localize`:@@conda.scripts.when.pre-link:before the package's files are linked (an old form)`;
    case 'pre-link.bat':
      return $localize`:@@conda.scripts.when.pre-link-windows:on Windows, before the package's files are linked (an old form)`;
    case 'post-link':
      return $localize`:@@conda.scripts.when.post-link:after the package's files are linked into the environment`;
    case 'post-link.bat':
      return $localize`:@@conda.scripts.when.post-link-windows:on Windows, after the package's files are linked into the environment`;
    case 'pre-unlink':
      return $localize`:@@conda.scripts.when.pre-unlink:before the package's files are removed from the environment`;
    case 'pre-unlink.bat':
      return $localize`:@@conda.scripts.when.pre-unlink-windows:on Windows, before the package's files are removed from the environment`;
  }
  return '';
}

function condaWhenOther(s: LinkScript): string {
  switch (`${s.action}${s.windows ? '.bat' : ''}`) {
    case 'post-link':
      return $localize`:@@conda.scripts.when.other-post-link:after the files of ${s.package}:package: are linked into an environment that holds this package`;
    case 'post-link.bat':
      return $localize`:@@conda.scripts.when.other-post-link-windows:on Windows, after the files of ${s.package}:package: are linked into an environment that holds this package`;
    case 'pre-unlink':
      return $localize`:@@conda.scripts.when.other-pre-unlink:before the files of ${s.package}:package: are removed from an environment that holds this package`;
    case 'pre-unlink.bat':
      return $localize`:@@conda.scripts.when.other-pre-unlink-windows:on Windows, before the files of ${s.package}:package: are removed from an environment that holds this package`;
    case 'post-unlink':
      return $localize`:@@conda.scripts.when.other-post-unlink:after the files of ${s.package}:package: are removed from an environment that holds this package`;
    case 'post-unlink.bat':
      return $localize`:@@conda.scripts.when.other-post-unlink-windows:on Windows, after the files of ${s.package}:package: are removed from an environment that holds this package`;
  }
  return '';
}

/** The words of each format whose scripts Quader keeps. */
const WORDS: Readonly<Record<string, (own: string) => ScriptWords>> = {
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
  // formats/rpm.md R-RPM-8530; a header holds no entry that is no file.
  rpm: () => ({
    run: 'scriptlets',
    heading: $localize`:@@rpm.scripts.heading:Scriptlet`,
    when: rpmWhen,
    files: $localize`:@@rpm.scripts.architecture:Scriptlets for the architecture`,
    notFile: '',
    none: (label) => $localize`:@@rpm.scripts.none:The file for ${label}:label: has no scriptlet.`,
    rewritten: $localize`:@@rpm.scripts.rewritten:rpm replaces macros or fields in this text before it runs it.`,
    loading: $localize`:@@rpm.scripts.loading:Loading the scriptlets.`,
  }),
  // formats/alpine.md R-APK-11560
  apk: () => ({
    run: 'install-scripts',
    heading: $localize`:@@apk.scripts.heading:Install script`,
    when: apkWhen,
    files: $localize`:@@apk.scripts.architecture:Install scripts for the architecture`,
    notFile: $localize`:@@apk.scripts.not-file:is not a regular file in the package.`,
    none: (label) => $localize`:@@apk.scripts.none:The file for ${label}:label: has no install script.`,
    loading: $localize`:@@apk.scripts.loading:Loading the install scripts.`,
  }),
  // formats/conda.md R-CONDA-11570
  conda: (own) => ({
    run: 'link-scripts',
    heading: $localize`:@@conda.scripts.heading:Link script`,
    when: (path) => condaWhen(path, own),
    files: $localize`:@@conda.scripts.files:Link scripts for the build`,
    notFile: $localize`:@@conda.scripts.not-file:is not a regular file in the package.`,
    none: (label) => $localize`:@@conda.scripts.none:No link script is in the list of files of ${label}:label:.`,
    loading: $localize`:@@conda.scripts.loading:Loading the link scripts.`,
  }),
};

/** The words of a format for the scripts of the package `own`, null for one whose package files carry no scripts Quader keeps. */
export function scriptWords(format: string, own: string): ScriptWords | null {
  return Object.hasOwn(WORDS, format) ? WORDS[format]!(own) : null;
}
