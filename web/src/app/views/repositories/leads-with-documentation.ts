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
  // The README a version's page shows first comes with the format's screens (formats/pub.md R-PUB-026, package PUB-10).
  pub: false,
  conan: false,
};

/** Whether the packages of `format` lead with their documentation (R-UI-218): the routes and the links ask it without a shape. */
export function leadsWithDocumentation(format: string | null | undefined): boolean {
  return perFormat(LEADS_WITH_DOCUMENTATION, format, false);
}
