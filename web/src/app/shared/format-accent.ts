import { FormatName, perFormat } from './per-format';

/** Whether a format has a pair of its own in `_tokens.scss`. */
const OWN_ACCENT: Readonly<Record<FormatName, boolean>> = {
  npm: true,
  oci: true,
  nuget: true,
  deb: true,
  ansible: true,
  generic: true,
  clamav: false,
  terraform: false,
  huggingface: false,
  ollama: false,
  pypi: false,
  helm: false,
  go: false,
  maven: false,
  apk: false,
  conda: false,
  rpm: false,
  cargo: false,
  composer: false,
  rubygems: false,
  pub: false,
  conan: false,
  cran: false,
  vsx: false,
  hex: false,
};

/**
 * A format's accent (Q-UI-803): the one colour a format adds to Quader's pictures, a pair of a light and a dark value in
 * `_tokens.scss` (`--quader-format-accent-<format>`). It is used only inside a picture, the parcels and the glyph of the flow on
 * **Set up client** and the line over a code window's tab; the page's own controls and text keep the app's palette. A format without
 * a pair of its own takes the neutral pair.
 */
export function formatAccent(format: string | null | undefined): string {
  return perFormat(OWN_ACCENT, format, false) ? `var(--quader-format-accent-${format})` : 'var(--quader-format-accent)';
}

/**
 * The glyph a format adds to the picture of the flow, on a grid of 24: a stack of layers for an image, a parcel for every other
 * format. Drawn here, never a logo of the ecosystem (Q-UI-225 to Q-UI-227).
 */
export function formatGlyph(format: string | null | undefined): 'layers' | 'parcel' {
  return format === 'oci' ? 'layers' : 'parcel';
}
