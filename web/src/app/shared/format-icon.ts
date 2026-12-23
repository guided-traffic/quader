import { Component, computed, input } from '@angular/core';
import { FormatName, perFormat } from './per-format';
import { shownPicture } from './ui/own-picture';
import { Tooltip } from './ui/tooltip';

/**
 * What stands for a format wherever the UI names one (R-UI-006, R-UI-020, R-UI-021, Q-UI-225): the logo of the format's own ecosystem,
 * where its owner's terms allow a product to show it, or Quader's own format icon.
 *
 * A logo is a file of `web/public/formats/`, unchanged from its owner's source, named relative to the base href. `dark`
 * is the owner's own variant for a dark ground, shown in the dark scheme in place of `src`; `plate` puts a light plate
 * behind a mark that has no such variant and would sink into the dark ground (Q-UI-226). Each file's owner, source and
 * terms are in `web/public/formats/NOTICE.txt`, which the build appends to the notices (Q-UI-227).
 *
 * Quader's own icon (`custom`) is a box with a lid in the icon font's stroke, the format's `letter` in the box: drawn here, so it
 * imitates no owner's mark. `pending` says the format has an original logo whose use is not cleared yet; the generic format has
 * none to wait for.
 */
export type FormatIcon =
  | { readonly kind: 'logo'; readonly src: string; readonly dark: string | null; readonly plate: boolean }
  | { readonly kind: 'custom'; readonly letter: string; readonly pending: boolean };

/** A cleared logo: its owner's files, as `NOTICE.txt` records them. */
function logo(src: string, dark: string | null, plate = false): FormatIcon {
  return { kind: 'logo', src, dark, plate };
}

/** Quader's own icon for a format whose original logo may not be used yet (`pending`) or that has none. */
function custom(letter: string, pending: boolean): FormatIcon {
  return { kind: 'custom', letter, pending };
}

/**
 * Whether Quader may show each format's original logo (Q-UI-225, the owner's rule of 2026-12-02 for the formats without permission):
 * the one table that says it. A format shows its owner's logo only where the owner's terms, read and recorded in Q-UI-225 and
 * `NOTICE.txt`, allow this use; every other format shows Quader's own icon, and its tooltip says that the original cannot be used yet.
 * Switching a format to its original is one line here, once its owner's permission is recorded and its file lies in
 * `web/public/formats/` with its entry in `NOTICE.txt`.
 *
 * | Format | Icon | Why |
 * |---|---|---|
 * | `deb` | original | Debian's Open Use Logo, CC BY-SA 3.0, SPI's trademark policy allows it beside a product's description |
 * | `nuget` | original | the NuGet project's media repository, CC BY 2.0; no trademark guideline published (H-878) |
 * | `oci` | original | the Open Container Initiative's icon, Apache-2.0, the Linux Foundation's trademark usage (H-877); never Docker's whale |
 * | `helm` | original | the Helm project's icon of the CNCF's artwork, the Linux Foundation's trademark usage (H-3336) |
 * | `npm` | custom, pending | npm, Inc. allows its logos "only with our permission" |
 * | `ansible` | custom, pending | "Any use of the Ansible logos and marks without Ansible approval is prohibited" |
 * | `clamav` | custom, pending | no permission recorded for ClamAV's logo |
 * | `terraform` | custom, pending | no permission recorded for Terraform's logo |
 * | `huggingface` | custom, pending | no permission recorded for Hugging Face's logo |
 * | `ollama` | custom, pending | no permission recorded for Ollama's logo |
 * | `pypi` | custom, pending | no permission recorded for the Python Software Foundation's logos |
 * | `go` | custom, pending | no permission recorded for the Go project's logo |
 * | `maven` | custom, pending | no permission recorded for the Apache Software Foundation's Maven logo |
 * | `apk` | custom, pending | no permission recorded for Alpine Linux's or OpenWrt's logo; the letter is apk's own lower-case `a`, as npm's `n`, so it is not Ansible's `A` (Q-APK-58) |
 * | `conda` | custom, pending | no permission recorded for the conda project's logo |
 * | `rpm` | custom, pending | no permission recorded for the RPM project's logo |
 * | `cargo` | custom, pending | no permission recorded for the Rust project's Cargo logo |
 * | `composer` | custom, pending | no permission recorded for Composer's logo |
 * | `rubygems` | custom, pending | no permission recorded for Ruby Central's RubyGems logo |
 * | `pub` | custom, pending | no permission recorded for Google's Dart logo; the letter is pub's lower-case `p`, as npm's `n`, so it is not PyPI's `P` |
 * | `conan` | custom, pending | no permission recorded for Conan's logo |
 * | `cran` | custom, pending | no permission recorded for the R Foundation's R logo |
 * | `vsx` | custom, pending | no permission recorded for the Eclipse Foundation's Open VSX logo or Microsoft's VS Code logo |
 * | `hex` | custom, pending | no permission recorded for Hex's logo |
 * | `generic` | custom | plain files have no brand |
 */
const FORMAT_ICONS: Readonly<Record<FormatName, FormatIcon>> = {
  deb: logo('formats/deb/openlogo-nd.svg', null, true),
  nuget: logo('formats/nuget/nuget.svg', 'formats/nuget/nuget_96_mono_w.png'),
  oci: logo('formats/oci/oci-icon-color.svg', 'formats/oci/oci-icon-white.svg'),
  helm: logo('formats/helm/helm-icon-color.svg', 'formats/helm/helm-icon-white.svg'),
  npm: custom('n', true),
  ansible: custom('A', true),
  clamav: custom('C', true),
  terraform: custom('T', true),
  huggingface: custom('H', true),
  ollama: custom('O', true),
  pypi: custom('P', true),
  go: custom('G', true),
  maven: custom('M', true),
  apk: custom('a', true),
  conda: custom('C', true),
  rpm: custom('R', true),
  cargo: custom('C', true),
  composer: custom('C', true),
  rubygems: custom('R', true),
  pub: custom('p', true),
  conan: custom('C', true),
  cran: custom('R', true),
  vsx: custom('V', true),
  hex: custom('H', true),
  generic: custom('', false),
};

/** A key the format enum does not know: the box without a letter. */
const UNKNOWN: FormatIcon = custom('', false);

/** The one function that decides a format's icon. */
export function formatIcon(name: string): FormatIcon {
  return perFormat(FORMAT_ICONS, name, UNKNOWN);
}

/**
 * `<quader-format-icon [format]>`: the icon `formatIcon` decides, one em square, so the place sets its size with `font-size`. Where the
 * format's name stands as text beside it (R-UI-006: icon plus text), it is decoration: the logo has an empty `alt` and Quader's icon is
 * hidden from assistive technology, and a screen reader says the name once. Which variant of a logo shows follows Quader's theme, not
 * only the system's: the classes `logo-on-light` and `logo-on-dark` are switched by `_icons.scss` on `data-scheme` (an `<img>` cannot
 * read it). Quader's icon is drawn in `currentColor`, so it takes the colour of the text around it in both schemes; it holds no text of
 * the document, so it adds nothing to the visible text of what it stands in. Only `<quader-format-mark>` names the format.
 */
@Component({
  selector: 'quader-format-icon',
  template: `
    @let i = icon();
    @if (i.kind === 'logo') {
      <img [src]="i.src" alt="" [class.logo-on-light]="i.dark !== null" [class.plate]="i.plate" />
      @if (i.dark; as dark) {
        <img [src]="dark" alt="" class="logo-on-dark" />
      }
    } @else {
      <!-- A box with its lid, in the icon font's grid of 24 and its stroke; the format's letter in the box, the bare box's slot where
           it has none. -->
      <svg class="custom" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
        <rect x="2.75" y="3.25" width="18.5" height="5" rx="1.25" fill="none" stroke="currentColor" stroke-width="1.75" />
        <path
          d="M4.25 8.25v10.5c0 .83.67 1.5 1.5 1.5h12.5c.83 0 1.5-.67 1.5-1.5V8.25"
          fill="none"
          stroke="currentColor"
          stroke-width="1.75"
          stroke-linejoin="round"
        />
        @if (!i.letter) {
          <path d="M9.25 12.25h5.5" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
        }
      </svg>
      <!-- The letter is drawn by the stylesheet (::before), as a project's mark draws its letter: as text in the document, in the SVG or
           not, it would be visible text of the option, row or link around the icon that the element's name lacks (axe
           label-content-name-mismatch, the search's suggestions of an npm repository and an npm package, 2026-12-02). -->
      @if (i.letter) {
        <span class="letter" aria-hidden="true" [attr.data-letter]="i.letter"></span>
      }
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      inline-size: 1em;
      block-size: 1em;
      line-height: 1;
      /* Where it stands in running text, at the line's top (R-UI-175); its places (a format's name, a badge, a tile) are flex
         boxes that centre it. */
      vertical-align: top;
      position: relative;
    }
    .custom {
      display: block;
      inline-size: 100%;
      block-size: 100%;
    }
    /* The box's body, from the lid's lower edge (8.25 of 24) to its floor (20.25), less the stroke: the letter centred in it, 9.5 of
       24 high and bold, the weight of the stroke. */
    .letter {
      position: absolute;
      inset: 36% 0 16%;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 0.4em;
      font-weight: 700;
      line-height: 1;
    }
    .letter::before {
      content: attr(data-letter);
    }
    img {
      box-sizing: border-box;
      inline-size: 100%;
      block-size: 100%;
      padding: 0.0625em;
      border-radius: 0.1875em;
      object-fit: contain;
    }
    .plate {
      background: var(--quader-logo-plate);
    }
  `,
})
export class FormatIconView {
  /** The format's name as the API spells it (`deb`, `nuget`, `oci`, …). */
  readonly format = input.required<string>();

  protected readonly icon = computed(() => formatIcon(this.format()));
}

/**
 * The tooltip of a format's icon where it stands without the format's name (R-UI-020): the name, and for a format whose original logo
 * may not be used yet one sentence that says so (the owner, 2026-12-02).
 */
export function formatIconTip(format: string, name: string): string {
  const icon = formatIcon(format);
  return icon.kind === 'custom' && icon.pending
    ? $localize`:@@format.icon.pending:${name}:format:. We cannot use the original icon yet; we are working on it.`
    : name;
}

/**
 * `<quader-format-mark [format] [name]>`: the format's icon that leads a repository's row (R-UI-020, the owner's rule of 2026-12-02),
 * 32 px, the size of a project's mark beside a name with a second line, so that it fills the row's name and description. The format's
 * name is not written beside it: the icon is an image named by it (`role="img"`, `aria-label`), its tooltip says it under the pointer and
 * on the keyboard's focus (a stop of its own, as a class with a tooltip has), and for a format whose original logo may not be used yet
 * the tooltip adds that sentence.
 *
 * A repository with an icon of its own (`imageUrl`, R-UI-051) shows that at the same size, and the format's icon as a badge on its lower
 * right corner (Q-UI-2620); the name, the tooltip and the stop stay the format's, over the whole mark.
 */
@Component({
  selector: 'quader-format-mark',
  imports: [FormatIconView, Tooltip],
  template: `<span class="mark" role="img" tabindex="0" [attr.aria-label]="name()" [quaderTooltip]="tip()"
    >@if (picture.src(); as src) {<span class="quader-picture"
        ><img loading="lazy" decoding="async" alt="" width="32" height="32" draggable="false" [src]="src" (error)="picture.failed()" /></span
      ><quader-format-icon class="format-on-picture" [format]="format()" />} @else {<quader-format-icon [format]="format()" />}</span
  >`,
  host: { class: 'quader-format-mark' },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
    }
    .mark {
      display: inline-flex;
      position: relative;
      isolation: isolate;
      font-size: 2rem;
      color: var(--quader-text-muted);
      border-radius: var(--quader-radius-s);
    }
    .quader-picture {
      inline-size: 1em;
      block-size: 1em;
      border-radius: var(--quader-radius-m);
    }
  `,
})
export class FormatMark {
  /** The format's key (`npm`, `oci`). */
  readonly format = input.required<string>();
  /** The format's name as the screen shows it (`OCI (Docker)`): the icon's accessible name and its tooltip. */
  readonly name = input.required<string>();
  /** The address of the repository's own icon; null or absent for the format's alone. */
  readonly imageUrl = input<string | null | undefined>(null);

  protected readonly picture = shownPicture(this.imageUrl);
  protected readonly tip = computed(() => formatIconTip(this.format(), this.name()));
}
