import { HttpTestingController } from '@angular/common/http/testing';
import { Injectable } from '@angular/core';
import type { FormatDescriptor } from '../../app/api/repositories-api';
import {
  ANSIBLE_FORMAT,
  CLAMAV_DEFINITIONS_FORMAT,
  DEB_FORMAT,
  GENERIC_FORMAT,
  HUGGINGFACE_FORMAT,
  NUGET_FORMAT,
  OCI_FORMAT,
  PACKAGE_FORMAT,
  PYPI_FORMAT,
} from '../../app/api/testing/fakes-catalog';
import { FormatCatalog, withFormatWords } from '../../app/core/format-names';
import type { CatalogueFormat, CatalogueFormats } from '../data/answers';
import { descriptorOf } from '../data/formats';

/** A format of the fakes' catalogue as the catalogue's document `formats` carries it (bastion.md R-BAS-103, Q-BAS-590). */
export function catalogueFormat(f: FormatDescriptor): CatalogueFormat {
  return {
    name: f.name,
    displayName: f.displayName ?? f.name,
    classes: f.classes,
    clients: f.clients,
    patternSubject: f.patternSubject,
    packageNames: f.packageNames,
    systemOnly: f.systemOnly,
    namespaces: f.namespaces,
    signatureKinds: f.signatureKinds,
    vulnerabilityScanning: f.vulnerabilityScanning,
    wiki: f.wiki,
  };
}

/**
 * The document `formats` of the Bastion's specs: the fakes' formats, generic's and OCI's with every client the server's descriptors name
 * (internal/formats/generic, internal/formats/oci; the fakes' carry fewer), and a format whose descriptor names no client, as RubyGems'
 * did on 2026-12-19. Bytes to a few kilobytes.
 */
export const CATALOGUE_FORMATS: CatalogueFormats = {
  formats: [
    ...[PACKAGE_FORMAT, NUGET_FORMAT, DEB_FORMAT, ANSIBLE_FORMAT, CLAMAV_DEFINITIONS_FORMAT, HUGGINGFACE_FORMAT, PYPI_FORMAT].map(catalogueFormat),
    {
      ...catalogueFormat(OCI_FORMAT),
      clients: [
        { id: 'docker', displayName: 'Docker CLI (with Buildx)' },
        { id: 'podman', displayName: 'Podman' },
        { id: 'helm', displayName: 'Helm' },
        { id: 'docker-model', displayName: 'Docker Model Runner (docker model)' },
        { id: 'modctl', displayName: 'modctl' },
        { id: 'kit', displayName: 'KitOps (kit)' },
        { id: 'wkg', displayName: 'wkg' },
        { id: 'oras', displayName: 'ORAS' },
      ],
    },
    {
      ...catalogueFormat(GENERIC_FORMAT),
      clients: [
        { id: 'curl', displayName: 'curl' },
        { id: 'wget', displayName: 'wget' },
        { id: 'powershell', displayName: 'PowerShell (Invoke-WebRequest)' },
      ],
    },
    { ...catalogueFormat(PACKAGE_FORMAT), name: 'rubygems', displayName: 'RubyGems', clients: [], namespaces: null, signatureKinds: [] },
  ],
};

/** Answers every open read of the formats with the document. */
export function answerFormats(http: HttpTestingController, doc: CatalogueFormats = CATALOGUE_FORMATS): void {
  for (const r of http.match('/ui/data/v1/formats')) r.flush(doc);
}

/**
 * The catalogue's formats answered at once, for a spec that renders a view outside the HTTP testing backend: what `BastionFormatCatalog`
 * makes of {@link CATALOGUE_FORMATS}.
 */
@Injectable()
export class CatalogueFormatsAtOnce extends FormatCatalog {
  override formats(): Promise<readonly FormatDescriptor[]> {
    return Promise.resolve(withFormatWords(CATALOGUE_FORMATS.formats.map(descriptorOf)));
  }
}
