import notice from '../../../public/formats/NOTICE.txt' with { loader: 'text' };
import debian from '../../../public/formats/deb/openlogo-nd.svg' with { loader: 'text' };
import nuget from '../../../public/formats/nuget/nuget.svg' with { loader: 'text' };
import ociColour from '../../../public/formats/oci/oci-icon-color.svg' with { loader: 'text' };
import ociWhite from '../../../public/formats/oci/oci-icon-white.svg' with { loader: 'text' };
import helmColour from '../../../public/formats/helm/helm-icon-color.svg' with { loader: 'text' };
import helmWhite from '../../../public/formats/helm/helm-icon-white.svg' with { loader: 'text' };
import { expectAccessible, renderScreen } from '../testing/screen';
import { spokenText } from '../testing/axe';
import { FormatIcon, FormatIconView, FormatMark, formatIcon, formatIconTip } from './format-icon';

/** The formats Quader has today; the UI holds no such list (FMT-001), the spec does to cover each answer. */
const FORMATS = ['generic', 'npm', 'nuget', 'oci', 'deb', 'ansible', 'clamav', 'helm'] as const;

/** The files a logo names: its mark and its variant for a dark ground. */
const files = (i: FormatIcon): string[] => (i.kind === 'logo' ? [i.src, ...(i.dark ? [i.dark] : [])] : []);

/** The SVG files of public/formats as text; a PNG is not a document and cannot carry script. */
const SVG: Readonly<Record<string, string>> = {
  'formats/deb/openlogo-nd.svg': debian,
  'formats/nuget/nuget.svg': nuget,
  'formats/oci/oci-icon-color.svg': ociColour,
  'formats/oci/oci-icon-white.svg': ociWhite,
  'formats/helm/helm-icon-color.svg': helmColour,
  'formats/helm/helm-icon-white.svg': helmWhite,
};

async function render(format: string) {
  return renderScreen(FormatIconView, { inputs: { format } });
}

describe('formatIcon', () => {
  it('R-UI-006 R-UI-021 Debian, NuGet and OCI show the logo of their owner, OCI the Open Container Initiative mark', () => {
    expect(formatIcon('deb')).toEqual({ kind: 'logo', src: 'formats/deb/openlogo-nd.svg', dark: null, plate: true });
    expect(formatIcon('nuget')).toEqual({
      kind: 'logo',
      src: 'formats/nuget/nuget.svg',
      dark: 'formats/nuget/nuget_96_mono_w.png',
      plate: false,
    });
    expect(formatIcon('oci')).toEqual({
      kind: 'logo',
      src: 'formats/oci/oci-icon-color.svg',
      dark: 'formats/oci/oci-icon-white.svg',
      plate: false,
    });
  });

  it('R-UI-006 Helm shows the Helm project icon of the CNCF artwork, its white variant on the dark scheme', () => {
    expect(formatIcon('helm')).toEqual({
      kind: 'logo',
      src: 'formats/helm/helm-icon-color.svg',
      dark: 'formats/helm/helm-icon-white.svg',
      plate: false,
    });
    expect(formatIconTip('helm', 'Helm')).toBe('Helm');
  });

  it('R-UI-020 npm, Ansible and ClamAV, whose logos may not be used yet, get Quader own icon with their letter, marked pending', () => {
    expect(formatIcon('npm')).toEqual({ kind: 'custom', letter: 'n', pending: true });
    expect(formatIcon('ansible')).toEqual({ kind: 'custom', letter: 'A', pending: true });
    expect(formatIcon('clamav')).toEqual({ kind: 'custom', letter: 'C', pending: true });
    // apk writes its name in lower case, as npm does, and its letter is not Ansible's (Q-APK-58).
    expect(formatIcon('apk')).toEqual({ kind: 'custom', letter: 'a', pending: true });
  });

  it('R-UI-020 the generic format, which has no brand, and a format the UI does not name get the bare box, not pending', () => {
    for (const name of ['generic', 'cocoapods', '', 'toString', '__proto__']) {
      expect(formatIcon(name)).toEqual({ kind: 'custom', letter: '', pending: false });
    }
  });

  it('R-UI-020 the tooltip is the format name, and for a pending format the sentence that the original cannot be used yet', () => {
    expect(formatIconTip('oci', 'OCI (Docker)')).toBe('OCI (Docker)');
    expect(formatIconTip('generic', 'Generic')).toBe('Generic');
    expect(formatIconTip('npm', 'npm')).toBe('npm. We cannot use the original icon yet; we are working on it.');
  });

  it('R-UI-001 every logo file is named in the notices with its owner, source and licence', () => {
    const logos = FORMATS.flatMap((f) => files(formatIcon(f)));
    expect(logos.length).toBe(7);
    const named = [...notice.matchAll(/^Files?: (.+)$/gm)].flatMap((m) =>
      (m[1] ?? '').replace(/ \([^)]*\)/g, '').split(', '),
    );
    for (const file of logos) {
      expect(named).toContain(file);
    }
    expect(notice).toContain('Quader is not affiliated with, sponsored or endorsed by any of them.');
    expect(notice).toContain('Debian is a registered trademark owned by Software in the Public Interest, Inc.');
    expect(notice).toContain('Creative Commons Attribution 2.0');
    expect(notice).toContain('Apache License, Version 2.0');
    expect(notice).toContain('Helm(R) is a registered trademark of The Linux Foundation');
  });

  it('R-UI-001 no logo carries a script, an event handler, a foreign object or a reference outside its own file', () => {
    // The files are served at Quader's origin without the page's CSP; opened on their own, an SVG document would run its
    // script there. The owners' files are taken unchanged, so this is checked rather than cleaned.
    const svgs = FORMATS.flatMap((f) => files(formatIcon(f))).filter((p) => p.endsWith('.svg'));
    for (const path of svgs) {
      const text = SVG[path];
      expect(text, `${path} is not checked here`).toBeDefined();
      expect(text).not.toMatch(/<script|<foreignObject|\son[a-z]+\s*=|javascript:|<!ENTITY[^>]*SYSTEM/i);
      for (const ref of (text ?? '').matchAll(/(?:href|src)\s*=\s*"([^"]*)"|url\(([^)]*)\)/g)) {
        expect(ref[1] ?? ref[2], `${path} refers outside itself`).toMatch(/^#/);
      }
    }
  });
});

describe('FormatIconView', () => {
  it('R-UI-006 a logo is an image with an empty alt and the owner variant for the dark scheme beside it, both hidden from assistive technology', async () => {
    const r = await render('oci');
    const imgs = [...r.root.querySelectorAll('img')];
    expect(imgs.map((i) => [i.getAttribute('src'), i.getAttribute('alt'), i.className])).toEqual([
      ['formats/oci/oci-icon-color.svg', '', 'logo-on-light'],
      ['formats/oci/oci-icon-white.svg', '', 'logo-on-dark'],
    ]);
    expect(r.root.querySelector('.material-icons')).toBeNull();
    expect(spokenText(r.root)).toBe('');
    await expectAccessible(r.root);
  });

  it('R-UI-006 a mark without a dark variant stands on the plate, in both schemes the same image', async () => {
    const r = await render('deb');
    const imgs = [...r.root.querySelectorAll('img')];
    expect(imgs.length).toBe(1);
    expect(imgs[0]?.getAttribute('src')).toBe('formats/deb/openlogo-nd.svg');
    expect(imgs[0]?.getAttribute('alt')).toBe('');
    expect(imgs[0]?.classList.contains('plate')).toBe(true);
    expect(imgs[0]?.classList.contains('logo-on-light')).toBe(false);
  });

  it('R-UI-020 a format without a cleared logo shows Quader own box with its letter, drawn in the text colour, hidden from assistive technology', async () => {
    const r = await render('npm');
    expect(r.root.querySelector('img')).toBeNull();
    const svg = r.root.querySelector('svg.custom')!;
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect([...svg.querySelectorAll('[stroke]')].every((e) => e.getAttribute('stroke') === 'currentColor')).toBe(true);
    // The letter is the stylesheet's: the icon holds no text of the document (axe label-content-name-mismatch).
    expect(r.root.querySelector('.letter')?.getAttribute('data-letter')).toBe('n');
    expect(r.root.textContent?.trim()).toBe('');
    expect(spokenText(r.root)).toBe('');
  });

  it('R-UI-006 the icon of every format holds no text of the document, so it adds no visible text to what it stands in', async () => {
    // A letter as text, in the SVG or not, is visible text of the search's suggestion, a chip or a row that the element's name lacks:
    // axe's label-content-name-mismatch in the browser (tests/23-search.spec.ts, the suggestions of an npm repository and an npm
    // package, 2026-12-02). jsdom has no layout, so axe cannot find it here; the absence of text is what holds it.
    for (const format of [...FORMATS, 'cocoapods']) {
      const r = await render(format);
      expect(r.root.textContent?.trim(), format).toBe('');
      expect(r.root.querySelector('svg text'), format).toBeNull();
    }
  });

  it('R-UI-006 another format replaces the icon', async () => {
    const r = await render('nuget');
    expect(r.root.querySelector('img')?.getAttribute('src')).toBe('formats/nuget/nuget.svg');
    r.fixture.componentRef.setInput('format', 'ansible');
    await r.fixture.whenStable();
    r.fixture.detectChanges();
    expect(r.root.querySelector('img')).toBeNull();
    expect(r.root.querySelector('.letter')?.getAttribute('data-letter')).toBe('A');
  });
});

describe('FormatMark', () => {
  async function mark(format: string, name: string) {
    return renderScreen(FormatMark, { inputs: { format, name } });
  }

  it('R-UI-020 the leading icon is an image named by the format, 32 px, a stop of the keyboard whose tooltip says the name', async () => {
    const r = await mark('oci', 'OCI (Docker)');
    const img = r.root.querySelector('[role="img"]') as HTMLElement;
    expect(img.getAttribute('aria-label')).toBe('OCI (Docker)');
    expect(img.getAttribute('tabindex')).toBe('0');
    // One em square (FormatIconView) at 2 rem: the 32 px of a project's mark beside a name with a second line.
    expect(getComputedStyle(img).fontSize).toBe('32px');
    expect(img.querySelectorAll('img').length).toBe(2);
    await expectAccessible(r.root);
  });

  it('R-UI-020 the icon of a pending format says that the original icon cannot be used yet, in its tooltip and its description', async () => {
    const r = await mark('ansible', 'Ansible Galaxy');
    const img = r.root.querySelector('[role="img"]') as HTMLElement;
    expect(img.getAttribute('aria-label')).toBe('Ansible Galaxy');
    img.dispatchEvent(new MouseEvent('mouseenter'));
    r.fixture.detectChanges();
    const bubble = document.querySelector('quader-tooltip');
    expect(bubble?.textContent?.trim()).toBe('Ansible Galaxy. We cannot use the original icon yet; we are working on it.');
    const described = img.getAttribute('aria-describedby')!;
    expect(document.getElementById(described)?.textContent).toBe('Ansible Galaxy. We cannot use the original icon yet; we are working on it.');
    img.dispatchEvent(new MouseEvent('mouseleave'));
  });
});
