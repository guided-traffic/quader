import { InjectionToken, Signal, Type, WritableSignal } from '@angular/core';
import type { ScheduledDeletion } from '../api/cleanup-api';
import { ApiError } from '../api/problem';
import { SignatureGateRefusedReason } from '../api/signatures-api';

/*
 * The places where a view offers an act of the main installation (R-UI-223). A view never acts: it reads through the abstract reads of
 * api/ and, at each place below, draws the component that the page composing it provides through the place's token (a page's
 * `providers`), while the slot says it is offered. The main installation's pages provide their acts (a dialog, a write, a check of the
 * session's permissions); an application without acts, the Bastion's web interface, provides none, and every place stays empty. A place
 * at the head of a page (a version's deprecation) is content the page projects into the view instead; the view names those slots itself.
 */

/** What a page provides at a place: the component that acts there, and whether it is offered now (a reader who may not act sees none). */
export interface ActSlot {
  readonly component: Type<unknown>;
  readonly offered: Signal<boolean>;
}

/** The artifact an act of a signature gate is about (R-SIG-070): its name as a reader names it, its digest and why the gate refuses it. */
export interface GateActArtifact {
  readonly name: string;
  readonly sha256: string;
  readonly reason: SignatureGateRefusedReason;
}

/** What a gate's acts share with the gate that shows them: whether one runs, and its refusal, which the gate shows above its decision. */
export interface GateActState {
  readonly busy: WritableSignal<boolean>;
  readonly error: WritableSignal<ApiError | null>;
}

/**
 * An act of a repository's signature gate (R-SIG-070, R-SIG-074): **Release for this repository** under a refused artifact, **Withdraw
 * release** under a released one, in the gate's box of a version's tab Signatures or of a file's page (`place: 'gate'`) and in the banner
 * of a refused artifact above a version's tabs (`place: 'banner'`). Offered to the holder of the triage right. The component receives the
 * inputs of {@link GateActInputs}.
 */
export const GATE_ACT = new InjectionToken<ActSlot>('GATE_ACT');

/**
 * The inputs of the component at {@link GATE_ACT}; `changed` is called after a release was granted or withdrawn. A record: the component
 * outlet takes its inputs as one.
 */
export interface GateActInputs extends Readonly<Record<string, unknown>> {
  readonly act: 'release' | 'withdraw';
  readonly place: 'gate' | 'banner';
  readonly repository: string;
  readonly artifact: GateActArtifact;
  /** The gate's state, null in a banner. */
  readonly state: GateActState | null;
  readonly changed: () => void;
}

/**
 * **Share by link** of a stored file (R-UI-278, storage.md R-STOR-112): at the end of a file's row in a folder and of a version's file.
 * The component receives {@link FileLinkActInputs} and draws nothing for a reader who may not create a link there. The place is offered
 * only where a link can exist: a local repository's stored file, never an image's (Q-STOR-538).
 */
export const FILE_LINK_ACT = new InjectionToken<ActSlot>('FILE_LINK_ACT');

/**
 * The inputs of the component at {@link FILE_LINK_ACT}: the repository that holds the file, its path there, and its `label` where its
 * upstream names it by a content address (Q-UI-2625).
 */
export interface FileLinkActInputs extends Readonly<Record<string, unknown>> {
  readonly repository: string;
  readonly path: string;
  readonly label?: string;
}

/**
 * **Upload collection** under a role's README note (R-ANS-061, Q-UI-1323): the component receives `project`, the project of the page, and
 * draws nothing for a reader who may publish into none of its Ansible Galaxy repositories.
 */
export const ROLE_UPLOAD_ACT = new InjectionToken<ActSlot>('ROLE_UPLOAD_ACT');

/**
 * The tab **Import log** of an Ansible collection's version (R-UI-063): the tasks of its local repository, which only the main
 * installation keeps. The component receives `repository`, `collection` and `version`; without the slot the version has no such tab.
 */
export const VERSION_IMPORT_LOG = new InjectionToken<ActSlot>('VERSION_IMPORT_LOG');

/**
 * **Add signature** at a version a repository's gate refuses for want of its publisher's signature (R-SIG-074, formats/ansible.md
 * Q-ANS-145): in the banner above the version's tabs, where a local repository holds the refused artifact (`place: 'banner'`), and in the
 * gate's box of the tab Signatures of a local or a virtual repository (`place: 'gate'`), whose operation stores it in its deployment
 * target. The component receives {@link SignatureAddActInputs} and draws nothing for a format whose signature is no detached one posted
 * to the version (only Ansible Galaxy's is, signatures.md R-SIG-031) or for a reader who may not deploy the package there.
 */
export const SIGNATURE_ADD_ACT = new InjectionToken<ActSlot>('SIGNATURE_ADD_ACT');

/** The inputs of the component at {@link SIGNATURE_ADD_ACT}; `changed` is called once a signature was added, and the view reads again. */
export interface SignatureAddActInputs extends Readonly<Record<string, unknown>> {
  /** `<project>/<key>` of the repository whose gate refuses the artifact: a local one, or a virtual one. */
  readonly repository: string;
  readonly place: 'banner' | 'gate';
  readonly format: string;
  /** The package as its format names it (`<namespace>.<name>` for a collection). */
  readonly package: string;
  readonly version: string;
  readonly changed: () => void;
}

/**
 * The acts beside a badge **Deletion scheduled** (storage.md R-STOR-041, api-and-ui.md Q-UI-2153): the rule's link for a reader who may
 * open its page, and **Keep**, which removes the rule's mark and keeps the version (or the file) against that rule. The component receives
 * {@link CleanupMarkActsInputs} and decides both in the repository the mark deletes from; it draws nothing for a reader who may do
 * neither.
 */
export const CLEANUP_MARK_ACTS = new InjectionToken<ActSlot>('CLEANUP_MARK_ACTS');

/**
 * The block **Properties** of a version in its tab Details (storage.md R-STOR-020, Q-STOR-621, Q-UI-1840): the properties of the
 * version's lead file, which the main installation shows and lets a holder of `annotate` edit. A Bastion carries no properties
 * (bastion.md Q-BAS-338) and provides no slot, so its view draws none. The component receives {@link VersionPropertiesInputs}.
 */
export const VERSION_PROPERTIES = new InjectionToken<ActSlot>('VERSION_PROPERTIES');

/** The inputs of the component at {@link VERSION_PROPERTIES}. */
export interface VersionPropertiesInputs extends Readonly<Record<string, unknown>> {
  /** `<project>/<key>` of the repository that holds the lead file. */
  readonly repository: string;
  /** The lead file's path there. */
  readonly path: string;
  /** The virtual repositories that hold the version and are available: read where the holder refuses the reader. */
  readonly through: readonly string[];
  /** The tab Details is open: the block reads only then. */
  readonly shown: boolean;
}

/** The inputs of the component at {@link CLEANUP_MARK_ACTS}; `changed` is called once the version was kept, and the view reads again. */
export interface CleanupMarkActsInputs extends Readonly<Record<string, unknown>> {
  /** The mark, which names the repository it deletes from: Keep is decided there, and a repository's rule stands there. */
  readonly mark: ScheduledDeletion;
  readonly changed: () => void;
  /** The mark is a generic file's own, not a version's: the sentence after Keep names the file. */
  readonly file: boolean;
  /** The mark is a recipe revision's of a Conan version: the sentence after Keep names the revision. */
  readonly revision: boolean;
  /** A row of a list: Keep alone, the rule named by the badge's tooltip, so that the row stays as narrow as the list's other marks. */
  readonly compact: boolean;
}

/**
 * **Owners** in a package's Details (R-API-048, R-AUTHZ-019): the owners of the package in each local repository that holds it and checks
 * package ownership, the reservation that covers it, adding and removing an owner, and who may publish its next version (R-AUTHZ-024).
 * The component receives {@link PackageOwnersActInputs}; only the main installation reads owners, so the Bastion provides no act and its
 * Details name none.
 */
export const PACKAGE_OWNERS_ACT = new InjectionToken<ActSlot>('PACKAGE_OWNERS_ACT');

/** The inputs of the component at {@link PACKAGE_OWNERS_ACT}. */
export interface PackageOwnersActInputs extends Readonly<Record<string, unknown>> {
  /** The package's normalized name, the one its owners are kept under. */
  readonly name: string;
  /** `<project>/<key>` of the repositories that hold a visible version. */
  readonly repositories: readonly string[];
}

/**
 * Whether a background download of a model waits or runs in one of the repositories that hold it (formats/huggingface.md R-HF-014,
 * R-UI-213): the model's page and its commit's page read themselves again every few seconds while one does. The main installation reads
 * its remote repositories' download queues; an application without them (the Bastion's web interface) provides nothing, and the pages
 * read at their idle cadence.
 */
export const MODEL_DOWNLOADING = new InjectionToken<(repositories: readonly string[], name: string) => Promise<boolean>>('MODEL_DOWNLOADING');

/**
 * **Block this extension** and **Block this publisher** in a VS Code extension's details (formats/vsx.md R-VSX-025, Q-VSX-77): a package rule
 * of the extension's ID and a section rule `<namespace>.*` of the remote repository that holds the version, as the tab Upstream writes them
 * (R-VSX-021). The component receives {@link VsxBlockActInputs} and draws nothing for a reader who may not manage the repository.
 */
export const VSX_BLOCK_ACT = new InjectionToken<ActSlot>('VSX_BLOCK_ACT');

/** The inputs of the component at {@link VSX_BLOCK_ACT}; `changed` is called after a rule was written, and the view reads again. */
export interface VsxBlockActInputs extends Readonly<Record<string, unknown>> {
  /** `<project>/<key>` of the remote repository whose rules decide. */
  readonly repository: string;
  /** The extension's ID, `<namespace>.<name>`. */
  readonly id: string;
  readonly namespace: string;
  readonly changed: () => void;
}

/**
 * **Delete** of a Conan recipe revision or binary on a version's tab Revisions (formats/conan.md R-CONAN-015, Q-CONAN-76): at the end of
 * the revision's or the binary's row, as a file's Delete stands at the end of its row among a repository's files. `allowed` says whether
 * the reader may delete at a path of a repository, so the view adds the binaries' column of the act only where it is offered. The component
 * receives {@link ConanDeleteActInputs}, asks with the revision named by its time and a binary by its configuration, and deletes the part's
 * folder, which goes to the trash can as one entry.
 */
export const CONAN_DELETE_ACT = new InjectionToken<ConanDeleteSlot>('CONAN_DELETE_ACT');

/** The place of {@link CONAN_DELETE_ACT}: the component, whether it is offered, and the reader's permission `delete` at a path. */
export interface ConanDeleteSlot extends ActSlot {
  readonly allowed: (repository: string, path: string) => Promise<boolean>;
}

/** The inputs of the component at {@link CONAN_DELETE_ACT}; `changed` is called after the part was deleted, and the view reads again. */
export interface ConanDeleteActInputs extends Readonly<Record<string, unknown>> {
  /** `<project>/<key>` of the local repository that holds the part. */
  readonly repository: string;
  /** The part's folder there: `<name>/<version>/<user>/<channel>/<rrev>`, or `…/<rrev>/package/<package ID>` for a binary. */
  readonly path: string;
  readonly part: 'recipe' | 'binary';
  /** The version as a reader names it, "acme-net 2.4.1". */
  readonly version: string;
  /** The recipe revision's time, which names it, and a binary's recipe revision. */
  readonly time: string;
  /** A binary's configuration, `Linux · x86_64 · gcc 13 · Release`; '' for a recipe revision. */
  readonly configuration: string;
  /** What goes with the part: a recipe revision's binaries, a binary's package revisions. */
  readonly with: number;
  /** The recipe revision is the version's latest. */
  readonly latest: boolean;
  /** The recipe revision is the version's only one: the version goes with it. */
  readonly only: boolean;
  /** Where the page goes once the version went with its only recipe revision. */
  readonly gone: readonly string[];
  readonly changed: () => void;
}
