import { NgComponentOutlet } from '@angular/common';
import { Component, computed, inject, input, output, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PackageVersion } from '../../api/packages-api';
import { SignatureReads } from '../../api/signature-reads';
import { repositoryCommands } from '../../core/project-links';
import { REPOSITORIES_SHOWN } from '../../core/repositories-shown';
import { CopyButton } from '../../shared/copy-button';
import { valueOf } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { NoValue } from '../../shared/ui/no-value';
import { Tooltip } from '../../shared/ui/tooltip';
import { VSX_BLOCK_ACT, VsxBlockActInputs } from '../acts';
import { originParts, registrySignatureMark } from '../signatures/signature-words';
import { VsxExtension, VsxHolder, VsxSignature, vsxHolders } from './vsx-facts';

/**
 * The block of a VS Code extension's version (formats/vsx.md R-VSX-025): its display name, the publisher with Open VSX's
 * verified mark as the upstream's claim, who published it, the categories and the VS Code engine; **Platforms**, each target platform with
 * its date and the signature of its stored .vsix (R-VSX-015, Q-VSX-78); the extension's UUID and the signatures' key IDs in the details,
 * with their copy action (R-UI-283). A version a local repository holds says who uploaded it, and one a virtual repository serves names the
 * member that holds it, where the caller may read that member (R-VSX-034, Q-VSX-103): both of the version's signature report, whose
 * failure the tab Signatures shows. Block this extension and Block this publisher are the act at `VSX_BLOCK_ACT` (Q-VSX-77), given the
 * remote repository that holds the version.
 */
@Component({
  selector: 'quader-vsx-extension',
  imports: [NgComponentOutlet, RouterLink, CopyButton, DataTable, Disclosure, Loading, NoValue, TimePipe, Tooltip],
  template: `
    @let x = extension();
    <dl class="facts" data-testid="vsx-extension">
      @if (x.displayName) {
        <dt i18n="@@vsx.fact.display-name">Display name</dt>
        <dd translate="no">{{ x.displayName }}</dd>
      }
      <dt i18n="@@vsx.fact.publisher">Publisher</dt>
      <dd>
        <span translate="no">{{ x.namespaceDisplayName || x.namespace }}</span>
        @if (x.namespaceDisplayName && x.namespaceDisplayName !== x.namespace) {
          &ngsp;<code class="muted" translate="no">{{ x.namespace }}</code>
        }
        @if (x.verified) {
          &ngsp;<span class="badge" data-testid="vsx-verified" [quaderTooltip]="verifiedTip" tabindex="0"
            ><span class="material-icons" aria-hidden="true">verified</span><ng-container i18n="@@vsx.verified">Verified by the upstream</ng-container></span
          >
        }
      </dd>
      @if (x.publishedBy) {
        <dt i18n="@@vsx.fact.published-by">Published by</dt>
        <dd translate="no">{{ x.publishedBy }}</dd>
      }
      @if (x.categories.length > 0) {
        <dt i18n="@@vsx.fact.categories">Categories</dt>
        <dd translate="no">{{ x.categories.join(', ') }}</dd>
      }
      @if (x.preRelease) {
        <dt i18n="@@vsx.fact.release">Release</dt>
        <dd>
          <span class="badge info" data-testid="vsx-pre-release" [quaderTooltip]="preReleaseTip" tabindex="0" i18n="@@vsx.pre-release">Pre-release</span>
        </dd>
      }
      @if (x.engine) {
        <dt i18n="@@vsx.fact.engine">VS Code engine</dt>
        <dd><code translate="no">{{ x.engine }}</code></dd>
      }
      @if (reading()) {
        <dt i18n="@@sig.origin">Origin</dt>
        <dd><quader-loading [inline]="true" i18n="@@vsx.origin.loading">Loading the origin.</quader-loading></dd>
      }
      @for (h of holders(); track h.repository) {
        @if (h.origin; as o) {
          <dt i18n="@@sig.origin">Origin</dt>
          <dd data-testid="vsx-origin">
            <span class="dot-separated">@for (part of originParts(o); track $index) {<span>{{ part }}</span>}</span>
            @if (several()) {
              &ngsp;<span class="muted" translate="no">{{ h.repository }}</span>
            }
          </dd>
        }
        @if (h.members.length > 0) {
          <dt i18n="@@vsx.fact.member">Member</dt>
          <dd data-testid="vsx-member">
            @for (m of h.members; track m) {
              <a [routerLink]="link(m)" translate="no">{{ m }}</a>&ngsp;
            }
            <span class="muted" i18n="@@vsx.member.of">of {{ h.repository }}</span>
          </dd>
        }
      }
    </dl>

    <h2 i18n="@@vsx.platforms">Platforms</h2>
    <quader-data-table class="vsx-platforms" data-testid="vsx-platforms" [caption]="platformsCaption" [columns]="platformColumns" [empty]="false">
      @for (p of x.platforms; track p.platform) {
        <tr>
          <th scope="row">
            <code translate="no">{{ p.platform }}</code>
            @if (p.preRelease && !x.preRelease) {
              &ngsp;<span class="badge" i18n="@@vsx.pre-release">Pre-release</span>
            }
          </th>
          <td>
            @if (p.published) {
              <time [attr.datetime]="p.published">{{ p.published | time }}</time>
            } @else {
              <quader-no-value />
            }
          </td>
          <td>
            @if (!p.stored) {
              <span class="muted" i18n="@@vsx.signature.not-stored">Not stored yet</span>
            } @else {
              <span [class]="'badge ' + signatureTone(p.signature)" [quaderTooltip]="signatureTip(p.signature)" tabindex="0"
                ><span class="material-icons" aria-hidden="true">{{ signatureIcon(p.signature) }}</span>{{ signatureWord(p.signature) }}</span
              >
            }
          </td>
        </tr>
      }
    </quader-data-table>

    <quader-disclosure [inline]="true" [heading]="detailsHeading">
      <dl class="facts vsx-details">
        <dt i18n="@@vsx.fact.uuid">Extension UUID</dt>
        <dd class="with-copy"><code translate="no">{{ x.uuid }}</code><quader-copy-button class="on-line" [value]="x.uuid" [label]="copyUuid" /></dd>
        @for (p of keyed(); track p.platform) {
          <dt><ng-container i18n="@@vsx.fact.key-id">Signing key ID</ng-container>&ngsp;<code translate="no">{{ p.platform }}</code></dt>
          <dd class="with-copy"><code translate="no">{{ p.keyId }}</code><quader-copy-button class="on-line" [value]="p.keyId" [label]="copyKey" /></dd>
        }
      </dl>
    </quader-disclosure>

    @if (blockAct && blockInputs(); as b) {
      <ng-container *ngComponentOutlet="blockAct.component; inputs: b" />
    }
  `,
  styles: `
    :host {
      display: block;
      margin-block-end: var(--quader-space-5);
    }
    .vsx-platforms {
      margin-block-end: var(--quader-space-3);
    }
    .vsx-details dt code {
      font-weight: normal;
    }
    /* A long ID wraps beside its copy button, which stays on the ID's first line at any width. */
    .vsx-details dd.with-copy {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    .vsx-details dd.with-copy > code {
      min-width: 0;
      overflow-wrap: anywhere;
    }
    .vsx-details dd.with-copy > quader-copy-button {
      flex: none;
    }
  `,
})
export class VsxExtensionView {
  /** Block this extension and Block this publisher, where the application offers them (the main installation, package-acts.ts). */
  protected readonly blockAct = inject(VSX_BLOCK_ACT, { optional: true });

  readonly extension = input.required<VsxExtension>();
  readonly version = input.required<PackageVersion>();
  /** After a block: the page reads the version again, so its notes show the new decision (R-UI-213). */
  readonly changed = output<void>();

  protected readonly detailsHeading = $localize`:@@vsx.details:Technical details`;
  protected readonly platformsCaption = $localize`:@@vsx.platforms.caption:Target platforms of this version`;
  protected readonly platformColumns: readonly TableColumn[] = [
    { id: 'platform', label: $localize`:@@vsx.platforms.platform:Platform` },
    { id: 'published', label: $localize`:@@vsx.platforms.published:Published` },
    { id: 'signature', label: $localize`:@@vsx.platforms.signature:Signature` },
  ];
  protected readonly copyUuid = $localize`:@@vsx.copy-uuid:Copy the extension's UUID`;
  protected readonly copyKey = $localize`:@@vsx.copy-key:Copy the key ID`;
  protected readonly preReleaseTip = $localize`:@@vsx.pre-release.tip:The publisher marks this version as a pre-release. An editor installs it only where its user asks for pre-releases.`;
  protected readonly verifiedTip = $localize`:@@vsx.verified.tip:Open VSX states that the publisher owns this namespace. It is the upstream's claim; Quader does not check it.`;

  /** The platforms whose stored .vsix was checked with a key, for the details. */
  protected readonly keyed = computed(() => this.extension().platforms.filter((p) => p.stored && p.keyId !== ''));
  /** The first remote repository that holds the version: its rules decide what the editors get through it. */
  protected readonly holder = computed(() => this.version().repositories.find((r) => r.class === 'remote')?.key ?? null);
  protected readonly blockInputs = computed<VsxBlockActInputs | null>(() => {
    const repository = this.holder();
    const x = this.extension();
    return repository ? { repository, id: x.id, namespace: x.namespace, changed: () => this.changed.emit() } : null;
  });

  // ---- Who uploaded the version, and the member a virtual repository has it from (R-VSX-034) ----

  private readonly signatures = inject(SignatureReads);
  /** A local or a virtual repository holds the version, and the page may name repositories (a Bastion that hides them does not). */
  private readonly shown = inject(REPOSITORIES_SHOWN);
  private readonly asked = computed(
    () => {
      const v = this.version();
      return this.shown() && v.repositories.some((r) => r.class !== 'remote') ? { id: v.packageId, version: v.version } : undefined;
    },
    { equal: (a, b) => a?.id === b?.id && a?.version === b?.version },
  );
  private readonly report = resource({ params: this.asked, loader: ({ params }) => this.signatures.version(params.id, params.version) });
  protected readonly reading = computed(() => this.report.isLoading() && valueOf(this.report) === undefined);
  protected readonly holders = computed<readonly VsxHolder[]>(() => vsxHolders(valueOf(this.report)));
  /** Several local repositories hold the version: each origin then names its repository. */
  protected readonly several = computed(() => this.holders().filter((h) => h.origin !== null).length > 1);
  protected readonly originParts = originParts;
  protected readonly link = repositoryCommands;

  /** The words of a file's fact for the same check (Q-UI-2582), so the platform and the file's page say one thing. */
  protected signatureWord(s: VsxSignature): string {
    switch (s) {
      case 'verified':
        return registrySignatureMark('valid').word;
      case 'key_unavailable':
        return registrySignatureMark('no_key').word;
      default:
        return $localize`:@@sig.state.none:No signature`;
    }
  }

  protected signatureTip(s: VsxSignature): string {
    switch (s) {
      case 'verified':
        return $localize`:@@vsx.signature.verified.tip:The upstream registry's signature matches the file, checked with the key the remote stored. It confirms where the file came from, not who wrote it.`;
      case 'key_unavailable':
        return $localize`:@@vsx.signature.key-unavailable.tip:The upstream lists a signature, but does not serve the key to check it. It is checked once the remote stores the key.`;
      default:
        return $localize`:@@vsx.signature.not-signed.tip:No registry signed this file: its upstream lists no signature, or it was uploaded to a local repository.`;
    }
  }

  protected signatureIcon(s: VsxSignature): string {
    return s === 'verified' ? 'verified' : s === 'key_unavailable' ? 'key_off' : 'remove_moderator';
  }

  protected signatureTone(s: VsxSignature): string {
    return s === 'verified' ? 'ok' : s === 'key_unavailable' ? 'warn' : '';
  }
}
