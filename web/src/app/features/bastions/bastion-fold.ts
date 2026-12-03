import { Injectable, inject } from '@angular/core';
import { Bastion } from '../../api/bastions-api';
import { DownloadLinkConnection } from '../../api/download-links-api';
import { BrowserStorage } from '../../core/storage';
import { SessionStore } from '../../core/session-store';
import { handoverRows } from './bastion-handover';
import { catalogueNote, contactHealth, edgeBelowFigures, sharing, tokenHealth } from './bastion-state';
import { unlistedContacts } from './egress';

/**
 * A warning of a Bastion's card that the head's state badge does not say (R-UI-240, Q-UI-1665), in a few words: what the head of a
 * folded card names, so a fold never hides a warning. `kind` names the line inside the card it stands for.
 */
export interface HeadWarning {
  readonly kind:
    | 'catalogue'
    | 'handover'
    | 'edge'
    | 'egress-unlisted'
    | 'egress-empty'
    | 'versions'
    | 'deployment'
    | 'valkey-unavailable'
    | 'valkey-refused'
    | 'token-expired'
    | 'token-soon';
  readonly text: string;
}

/**
 * The warnings of a Bastion's card beyond its state (R-UI-240, Q-UI-1665), in the order the card shows their lines: the web interface
 * that builds nothing, a connection whose files still come through the main installation (one the main installation cannot hand over, or
 * one whose last handover at a replica failed, H-1480), the edge's figure below the flood figures, an
 * address the Bastion connects from that is not listed (or none listed after a contact), the replicas (different versions, a deployment
 * silent beside another, a Valkey unreachable or refused as the main installation's, Q-UI-1667) and a token expired or about to expire.
 * The same rules as the lines themselves. The state **Contact lost** or **Disable not confirmed** is the badge's and not repeated: no
 * replica heard while the registration is not disabled is **Contact lost** by the same rule (`contactHealth`), so the head never says it
 * beside **Connected**; a standing fact of the deployment (a catalogue a restart loses) is no warning (Q-UI-1661).
 */
export function headWarnings(b: Bastion, now: number, connections: readonly DownloadLinkConnection[] | null): HeadWarning[] {
  const out: HeadWarning[] = [];
  const note = catalogueNote(b)?.kind;
  if (note === 'refused' || note === 'unlisted' || note === 'no-url') {
    out.push({ kind: 'catalogue', text: $localize`:@@bastion.head-warning.catalogue:Web interface not built` });
  }
  if (b.switches.handover && handoverRows(b.status, connections).some((r) => r.warn)) {
    out.push({ kind: 'handover', text: $localize`:@@bastion.head-warning.handover:Files through the main installation` });
  }
  if (edgeBelowFigures(b) !== null) {
    out.push({ kind: 'edge', text: $localize`:@@bastion.head-warning.edge:Ingress below the flood figures` });
  }
  if (unlistedContacts(b).length > 0) {
    out.push({ kind: 'egress-unlisted', text: $localize`:@@bastion.head-warning.egress-unlisted:Address not listed` });
  } else if (b.egress.length === 0 && b.contacts.length > 0) {
    out.push({ kind: 'egress-empty', text: $localize`:@@bastion.head-warning.egress-empty:No address listed` });
  }
  const contacts = contactHealth(b, now);
  if (contacts.kind === 'current' && contacts.releases.length > 1) {
    out.push({ kind: 'versions', text: $localize`:@@bastion.head-warning.versions:Different versions` });
  }
  if (contacts.kind === 'current' && contacts.silentDeployments.length > 0) {
    out.push({ kind: 'deployment', text: $localize`:@@bastion.head-warning.deployment:Deployment without contact` });
  }
  const shared = sharing(b, now)?.kind;
  if (shared === 'unavailable') out.push({ kind: 'valkey-unavailable', text: $localize`:@@bastion.head-warning.valkey-unavailable:Valkey unreachable` });
  if (shared === 'refused') out.push({ kind: 'valkey-refused', text: $localize`:@@bastion.head-warning.valkey-refused:Valkey of the main installation` });
  const tokens = tokenHealth(b, now).kind;
  if (tokens === 'expired') out.push({ kind: 'token-expired', text: $localize`:@@bastion.head-warning.token-expired:Token expired` });
  if (tokens === 'soon') out.push({ kind: 'token-soon', text: $localize`:@@bastion.head-warning.token-soon:Token expires soon` });
  return out;
}

/**
 * Which Bastion cards the viewer folded or opened (R-UI-240, Q-UI-1640, Q-UI-1665): one entry per Bastion, true for open and false for
 * folded, in the browser's local storage under `quader.admin.bastions.open.<principal>`, so two people on one browser keep their own.
 * Without an entry a card is folded, one Bastion or several, warning or not; a Bastion just created is entered open. A convenience of
 * one viewer: blocked or cleared storage leaves every card folded.
 */
@Injectable({ providedIn: 'root' })
export class BastionFold {
  private readonly storage = inject(BrowserStorage);
  private readonly session = inject(SessionStore);

  private key(): string | null {
    const name = this.session.whoami()?.principal?.name;
    return name ? `quader.admin.bastions.open.${name}` : null;
  }

  private read(): Record<string, boolean> {
    const key = this.key();
    if (!key) return {};
    try {
      const parsed: unknown = JSON.parse(this.storage.get('local', key) ?? '{}');
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
      return Object.fromEntries(Object.entries(parsed).filter((e): e is [string, boolean] => typeof e[1] === 'boolean'));
    } catch {
      return {};
    }
  }

  /** The viewer's choice for the card of `name`; undefined where the viewer made none. */
  choice(name: string): boolean | undefined {
    return this.read()[name];
  }

  /** The viewer opened or folded the card of `name`. */
  set(name: string, open: boolean): void {
    const key = this.key();
    if (!key) return;
    this.storage.set('local', key, JSON.stringify({ ...this.read(), [name]: open }));
  }
}
