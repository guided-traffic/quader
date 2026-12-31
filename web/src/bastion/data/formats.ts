import { FormatDescriptor } from '../../app/api/repositories-api';
import type { CatalogueFormat } from './answers';

/**
 * A format of the catalogue's document `formats` (bastion.md R-BAS-103, Q-BAS-590) as the views read a format: the members the document
 * carries, the main installation's own, and what only a screen of a repository's settings reads (presets, periods, the settings' schema,
 * the acts) at a neutral value, since no page of the Bastion shows it.
 */
export function descriptorOf(f: CatalogueFormat): FormatDescriptor {
  return {
    name: f.name,
    displayName: f.displayName,
    classes: f.classes as FormatDescriptor['classes'],
    clients: f.clients.map((c) => ({ id: c.id, displayName: c.displayName })),
    patternSubject: f.patternSubject as FormatDescriptor['patternSubject'],
    packageNames: f.packageNames,
    systemOnly: f.systemOnly,
    namespaces: f.namespaces as FormatDescriptor['namespaces'],
    signatureKinds: f.signatureKinds as FormatDescriptor['signatureKinds'],
    vulnerabilityScanning: f.vulnerabilityScanning,
    wiki: f.wiki,
    // The client addresses are the server's (R-ARCH-007): the set-up documents carry them, no page reads them from here.
    protocolBasePath: '',
    layout: f.name,
    upstreamPresets: [],
    defaultMetadataTtlSeconds: null,
    defaultNotFoundTtlSeconds: null,
    defaultMaxArtifactBytes: null,
    sourceAccess: false,
    pathPatterns: true,
    priorityMembers: false,
    pinsAndClaims: false,
    checksumSidecars: false,
    yanks: false,
    copies: false,
    renames: false,
    mirror: false,
    mirrorReach: null,
    passThrough: false,
    settingsSchema: null,
    folderProbe: null,
    unlistable: false,
    signingKeys: null,
    indexState: false,
    reindex: false,
    upstreamSignatures: false,
    screenUpload: null,
    clientsBaseUrl: null,
    refusedKeys: [],
    refusedKeysReason: null,
  };
}
