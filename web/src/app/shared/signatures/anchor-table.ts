import { DecimalPipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { SignatureAnchor } from '../../api/signatures-api';
import { DataTable, TableColumn } from '../ui/data-table';
import { NoValue } from '../ui/no-value';
import { Switch } from '../ui/switch';
import { TimeAgo } from '../ui/time-ago';
import { Tooltip } from '../ui/tooltip';
import { anchorKindWords, anchorScopeWords } from '../../views/signatures/signature-words';
import { Busy } from '../ui/busy';
import { HashDetails, HashFact, fingerprintFact, fingerprintsOf, keyIdFact } from '../ui/hash-details';
import { Unavailable } from '../ui/unavailable';
import { AnchorExpiry, anchorExpiry, expiredAnchorTip, expiredMembersText, expiredMembersTip } from './anchor-expiry';
import { keyOwnerName } from './key-name';

/**
 * What a row of the table may offer: its switch, its removal, or nothing. `fixed` offers both unavailable, with the reason as their
 * tooltip: an anchor of the Helm configuration, which only the configuration changes (R-UI-270).
 */
export interface AnchorRowControls {
  readonly toggle: boolean;
  readonly remove: boolean;
  readonly fixed?: boolean;
}

/**
 * A list of trust anchors (R-SIG-015, R-SIG-036, R-SIG-037): per anchor its title with what identifies its material under it (the
 * subject or fingerprint of its first certificate or key, a Sigstore identity's issuer), its kind, where it comes from, when it
 * stops verifying new signatures (`anchorExpiry`), the signatures it knows (`countedIn`), and whether it applies; an anchor a restore
 * suspended says so under its name until somebody decided about it (R-SIG-041). The page decides per row what
 * it offers (`controls`): a shipped anchor only its switch, an administrator's its switch and **Remove**, an anchor of the Helm
 * configuration both, greyed out with the key that sets it as their tooltip (R-UI-270); a project anchor that no longer applies because the switch is off says so. `project` names the project that owns each anchor instead of
 * where it comes from.
 *
 * One form at every width but a phone's (Q-UI-969, the rule of the lists of 2026-11-23): a table whose columns fit at 1,440 and
 * 1,024 px, the kind and the source (or the project) as a line under the anchor's name, the expiry as a relative time with the date
 * as its title (Q-UI-431); its rows stand as blocks only where even those columns do not fit (390 px).
 */
@Component({
  selector: 'quader-anchor-table',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Busy, DataTable, DecimalPipe, HashDetails, NoValue, Switch, TimeAgo, Tooltip, Unavailable],
  template: `
    <quader-data-table [caption]="caption()" [columns]="columns()" [empty]="anchors().length === 0" [emptyText]="emptyText()" group="trust-anchors">
      @for (a of anchors(); track a.id) {
        @let c = controls()(a);
        <tr [class.off]="!a.applied">
          <th scope="row">
            <span class="icon-name-text">
              <!-- The anchor by its name, its material by its owner's words; the fingerprints behind the button (R-UI-283). -->
              <span class="anchor-title"
                ><span translate="no">{{ a.title }}</span>
                @if (fingerprints(a); as facts) {
                  @if (facts.length > 0) {
                    <quader-hash-details [hashes]="facts" [label]="fingerprintsLabel(a)" />
                  }
                }</span
              >
              @if (identifies(a); as id) {
                <span class="secondary anchor-id" translate="no">{{ id }}</span>
              }
              <span class="secondary" data-testid="anchor-kind"
                >{{ kindWords(a.kind) }} ·
                @if (project()) {
                  <span translate="no">{{ a.project }}</span>
                } @else {
                  {{ scopeWords(a.scope) }}
                }
              </span>
              @if (a.suspendedAt) {
                <span class="secondary anchor-suspended" data-testid="anchor-suspended" tabindex="0" [quaderTooltip]="suspendedTip(a)" [quaderTooltipPin]="true">{{
                  suspendedWord
                }}</span>
              }
              @if (a.scope === 'project' && a.enabled && !a.applied) {
                <span class="secondary" data-testid="anchor-not-applied">{{ notApplied }}</span>
              }
            </span>
          </th>
          <td>
            @let e = expiry(a);
            @if (e.at; as at) {
              <quader-time-ago [class.warn]="e.allExpired" [at]="at" absolute="title" />
            } @else {
              <quader-no-value />
            }
            @if (e.allExpired) {
              <span class="secondary expiry-note" tabindex="0" [quaderTooltip]="expiredTip(a)" [quaderTooltipPin]="true">{{ expiredWord }}</span>
            } @else if (e.expired > 0) {
              <span class="secondary expiry-note" tabindex="0" [quaderTooltip]="membersTip(a.kind, e)" [quaderTooltipPin]="true">{{ membersText(e) }}</span>
            }
          </td>
          @if (showSignatures()) {
            <td class="num">{{ a.signatures | number }}</td>
          }
          @if (showState()) {
            <td class="state-cell">
              @if (c.toggle) {
                <quader-switch
                  [checked]="a.enabled"
                  [label]="switchName(a)"
                  [busy]="busy().has(a.id)"
                  [unavailable]="c.fixed ? fixedSwitch : ''"
                  (checkedChange)="switched.emit({ anchor: a, on: $event })"
                />
              } @else if (a.scope !== 'project') {
                <span class="word">{{ a.enabled ? onWord : offWord }}</span>
              } @else {
                <span class="word">{{ a.applied ? appliedWord : offWord }}</span>
              }
            </td>
          }
          <!-- A row without Remove leaves its action cell empty, as every list does for a row with nothing to do: the en dash of a
               missing value made a column of dashes beside the shipped anchors. -->
          @if (anyRemove()) {
            <td class="actions">
              @if (c.remove) {
                <button
                  class="btn btn-tertiary"
                  type="button"
                  [disabled]="busy().has(a.id)"
                  [quaderBusy]="busy().has(a.id)"
                  [quaderUnavailable]="c.fixed ? fixedRemove : ''"
                  (click)="remove.emit(a)"
                >
                  <ng-container i18n="@@sig.anchor.remove">Remove</ng-container><span class="visually-hidden">&ngsp;{{ a.title }}</span>
                </button>
              }
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    .anchor-id {
      overflow-wrap: anywhere;
    }
    .icon-name-text > .secondary {
      display: block;
    }
    .icon-name-text > .anchor-suspended {
      color: var(--quader-status-warn);
    }
    .anchor-title {
      display: inline-flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    /* As wide as its words, so that the bubble points at them; on two lines in a table, where one line took its width from the names. */
    .expiry-note,
    .anchor-suspended {
      inline-size: fit-content;
    }
    .expiry-note {
      max-inline-size: 9rem;
      text-wrap: balance;
    }
    .expiry-note,
    .anchor-suspended {
      cursor: inherit;
      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 1px;
      }
    }
    quader-data-table.stacked .expiry-note {
      max-inline-size: none;
    }
    .word {
      color: var(--quader-text-muted);
    }
  `,
})
export class AnchorTable {
  readonly anchors = input.required<readonly SignatureAnchor[]>();
  readonly caption = input.required<string>();
  readonly emptyText = input('');
  /** What each row offers. */
  readonly controls = input<(a: SignatureAnchor) => AnchorRowControls>(() => ({ toggle: false, remove: false }));
  /** The column of the project instead of the column of where the anchor comes from. */
  readonly project = input(false);
  /** The column of whether it applies. */
  readonly showState = input(true);
  /** The column of the signatures it knows; off for the installation's anchors on a project's page, whose readers are not told (Q-SIG-2080). */
  readonly showSignatures = input(true);
  /** Where the signatures are counted, which the column's help says: the installation, or each anchor's own project (R-UI-300). */
  readonly countedIn = input<'installation' | 'project'>('installation');
  /** Rows whose change is being saved. */
  readonly busy = input<ReadonlySet<number>>(new Set());
  readonly switched = output<{ readonly anchor: SignatureAnchor; readonly on: boolean }>();
  readonly remove = output<SignatureAnchor>();

  protected readonly anyRemove = computed(() => this.anchors().some((a) => this.controls()(a).remove));
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'title', label: $localize`:@@sig.anchor.col.title:Trust anchor`, width: '10rem', prefer: true },
    { id: 'expiry', label: $localize`:@@sig.anchor.col.expiry:Expires` },
    ...(this.showSignatures()
      ? [
          {
            id: 'signatures',
            label: $localize`:@@sig.anchor.col.signatures:Signatures`,
            numeric: true,
            help:
              this.countedIn() === 'project'
                ? $localize`:@@sig.anchor.col.signatures-help-project:The signatures this anchor knows, or whose time it proved, in its project.`
                : $localize`:@@sig.anchor.col.signatures-help:The signatures this anchor knows, or whose time it proved, in the installation's scope.`,
          },
        ]
      : []),
    ...(this.showState() ? [{ id: 'state', label: $localize`:@@sig.anchor.col.state:State` }] : []),
    ...(this.anyRemove() ? [{ id: 'actions', label: $localize`:@@sig.anchor.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  protected readonly kindWords = anchorKindWords;
  protected readonly scopeWords = anchorScopeWords;
  protected readonly onWord = $localize`:@@switch.on:On`;
  protected readonly offWord = $localize`:@@switch.off:Off`;
  protected readonly expiredWord = $localize`:@@sig.anchor.expired:expired`;
  protected readonly expiredTip = expiredAnchorTip;
  protected readonly membersText = expiredMembersText;
  protected readonly membersTip = expiredMembersTip;
  protected readonly appliedWord = $localize`:@@sig.anchor.applied:Applied`;
  /** The reasons of an anchor of the Helm configuration's switch and **Remove** (R-UI-268's words, R-UI-270). */
  protected readonly fixedSwitch = $localize`:@@sig.anchor.helm-switch:Set in signatures.anchors of the Helm configuration: change it there.`;
  protected readonly fixedRemove = $localize`:@@sig.anchor.helm-remove:Declared in signatures.anchors of the Helm configuration: remove it there.`;
  protected readonly notApplied = $localize`:@@sig.anchor.not-applied:Not applied: project anchors are switched off by an administrator.`;

  protected readonly suspendedWord = $localize`:@@sig.anchor.suspended:Switched off by a restore`;

  /** What a mark of a restore asks for (R-SIG-041): a comparison before the switch, or before a project's anchor, which has none, is relied on. */
  protected suspendedTip(a: SignatureAnchor): string {
    return a.scope === 'project'
      ? $localize`:@@sig.anchor.suspended-tip-project:A later change of this anchor could not be compared with the backup's state. Check its certificates, keys and restrictions before you rely on it; remove it and add it anew if it is wrong.`
      : $localize`:@@sig.anchor.suspended-tip:A later change of this anchor could not be compared with the backup's state. Check its certificates, keys and restrictions before you switch it on.`;
  }

  /** What identifies an anchor's material: a Sigstore identity's issuer and pattern, else its first certificate's or key's subject or fingerprint. */
  protected identifies(a: SignatureAnchor): string {
    if (a.kind === 'sigstore' && a.sigstore) {
      if (!a.sigstore.issuer && a.sigstore.identityPattern === '.*') return $localize`:@@sig.anchor.any-identity:Any identity of any issuer`;
      const who = a.sigstore.identity ?? a.sigstore.identityPattern ?? '';
      return [a.sigstore.issuer, who].filter((v) => v !== '').join(' · ');
    }
    const keys = a.fingerprints.length;
    const named = a.fingerprints.map((f) => keyOwnerName(f.subject)).find((n) => n !== null);
    if (named) return keys > 1 ? `${named} +${keys - 1}` : named;
    return keys > 1 ? $localize`:@@sig.anchor.keys:${keys}:count:\u00a0keys` : '';
  }

  /** The fingerprints of the anchor's material, each whole; a Sigstore identity's trust root is a name, not a fingerprint. */
  protected fingerprints(a: SignatureAnchor): readonly HashFact[] {
    const keys = a.fingerprints.filter((f) => f.kind !== 'sigstore');
    return keys.flatMap((f, i) => {
      const name = keyOwnerName(f.subject) ?? (keys.length > 1 ? $localize`:@@sig.anchor.key-n:Key ${i + 1}:n:` : $localize`:@@hash.fingerprint:Fingerprint`);
      const fact = fingerprintFact(f.value, name);
      // npm's key ID of a public key is the name its signatures carry: a hash, so a detail beside the fingerprint.
      return f.subject && keyOwnerName(f.subject) === null ? [fact, keyIdFact(f.subject, $localize`:@@sig.anchor.npm-key-id:npm key ID`)] : [fact];
    });
  }

  protected fingerprintsLabel(a: SignatureAnchor): string {
    return fingerprintsOf(a.title);
  }

  protected expiry(a: SignatureAnchor): AnchorExpiry {
    return anchorExpiry(a, Date.now());
  }

  protected switchName(a: SignatureAnchor): string {
    const title = a.title;
    return $localize`:@@sig.anchor.switch:Apply ${title}:title:`;
  }
}
