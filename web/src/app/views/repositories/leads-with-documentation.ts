/*
 * Whether a format's packages lead with their documentation, apart from the words of content-shape.ts: the links of a package (the
 * top bar's search among them) ask it on the first page, the content's words load with the pages that show content.
 */

import { FormatName, perFormat } from '../../shared/per-format';

/**
 * Whether a format's packages lead with their documentation (R-UI-218): documentation that belongs to the format and is regularly
 * present is what a package's name opens.
 */
const LEADS_WITH_DOCUMENTATION: Readonly<Record<FormatName, boolean>> = {
  ansible: true,
  npm: true,
  nuget: true,
  deb: false,
  oci: false,
  generic: false,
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
  // The client's validator asks every package for a README, which pub.dev's page of a package opens on too (formats/pub.md R-PUB-026).
  pub: true,
  conan: false,
  cran: false,
  // An extension's page leads with its facts and platforms; the readme stands below them (formats/vsx.md R-VSX-025).
  vsx: false,
  // Hex packs a package's README by default, and a release's page opens on it (formats/hex.md R-HEX-023, Q-HEX-55).
  hex: true,
};

/** Whether the packages of `format` lead with their documentation (R-UI-218): the routes and the links ask it without a shape. */
export function leadsWithDocumentation(format: string | null | undefined): boolean {
  return perFormat(LEADS_WITH_DOCUMENTATION, format, false);
}
