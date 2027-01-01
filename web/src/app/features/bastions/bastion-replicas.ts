import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Bastion, BastionContact } from '../../api/bastions-api';
import { AUDIT_CAPABILITY } from '../../core/navigation';
import { SessionStore } from '../../core/session-store';
import { ADDRESS_MARKS, PartsText } from '../../shared/break-parts';
import { formatCount } from '../../shared/format-count';
import { formatTime } from '../../shared/time-format';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { Figure, FigureText } from '../../shared/ui/figure';
import { TimeAgo } from '../../shared/ui/time-ago';
import { deploymentStates, ownFigures, rateText } from './bastion-shared-state';
import { Deployment, deployments, heardAt, judgedAt, listOrder, outOfStep, sinceText, unlistedText } from './bastion-state';
import { standing } from './presence';

/** The rows the open list shows before **Show all**; the page grows, nothing scrolls inside (R-UI-215). */
export const REPLICAS_SHOWN = 20;

/** A row of the open list. */
interface ReplicaRow {
  readonly contact: BastionContact;
  readonly at: string;
  /** How it is out of step, each in a few words in the warning's colour; the version stands in `version` where it is one of them. */
  readonly version: string;
  readonly versionWarns: boolean;
  readonly warnings: readonly string[];
  /** What it holds alone; empty where the replicas share the state, whose figures stand once in **Now**. */
  readonly figures: readonly string[];
  readonly rate: Figure | null;
  readonly cache: string | null;
}

/** The rows of one deployment, and the deployment they belong to. */
interface ReplicaGroup {
  readonly deployment: Deployment;
  readonly rows: readonly ReplicaRow[];
}

/**
 * The open section **Replicas** of a Bastion's card (R-UI-240, Q-UI-85440): the replicas that run or are silent, the silent ones first,
 * then those out of step, then by name, grouped by the base URL they report where there are several (Q-UI-1643). Under a replica's name
 * stand its address and version, how it is out of step, and what it holds alone. Under the list stand two closed lines: the contacts from
 * outside the listed networks, which count as no replica (Q-BAS-152060), and the replicas that said goodbye or were replaced.
 */
@Component({
  selector: 'quader-bastion-replicas',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, Disclosure, FigureText, PartsText, RouterLink, TimeAgo],
  template: `
    <quader-data-table [caption]="caption()" [columns]="columns" [empty]="groups().length === 0" [emptyText]="noneRuns" group="bastion-replicas">
      @for (g of groups(); track g.deployment.baseUrl) {
        <!-- A pair of deployments under one registration (Q-UI-1643): the replicas grouped by the base URL they report. -->
        @if (several()) {
          <tr class="group-row">
            <th scope="rowgroup" colspan="2" data-testid="bastion-deployment">{{ groupLabel(g.deployment) }}</th>
          </tr>
        }
        @for (r of g.rows; track r.contact.replica) {
          <tr data-testid="bastion-replica">
            <!-- The replica's name, and under it what is the same for most rows (Q-UI-959): the address it connected from and its version,
                 then how it is out of step. A name of 63 characters breaks after its hyphens. -->
            <th scope="row" class="wrap-name replica">
              <span translate="no">{{ r.contact.replica }}</span>
              <span class="secondary"
                ><span class="dot-separated" data-testid="bastion-contact-facts"
                  >@if (r.contact.clientAddress; as v) {<span translate="no"><quader-parts-text [value]="v" [marks]="addressMarks" /></span>}<span
                    [class.out-of-step]="r.versionWarns"
                    >{{ r.version }}</span
                  >@for (w of r.warnings; track w) {<span class="out-of-step">{{ w }}</span>}</span
                ></span
              >
              @if (r.figures.length > 0 || r.cache) {
                <span class="secondary"
                  ><span class="dot-separated" data-testid="bastion-replica-figures"
                    >@for (f of r.figures; track f) {<span>{{ f }}</span>}@if (r.rate; as rate) {<span><quader-figure [figure]="rate" /></span>}@if (r.cache) {<span>{{
                      r.cache
                    }}</span>}</span
                  ></span
                >
              }
            </th>
            <td><quader-time-ago [at]="r.at" absolute="title" [now]="now()" /></td>
          </tr>
        }
      }
    </quader-data-table>
    @if (hidden() > 0) {
      <p class="more">
        <button class="btn btn-default btn-sm" type="button" data-testid="bastion-replicas-all" (click)="all.set(true)">{{ showAllText() }}</button>
      </p>
    }

    @if (unlistedText(); as heading) {
      <quader-disclosure class="beside" data-testid="bastion-unlisted" [inline]="true" [heading]="heading" [hint]="notCounted" [help]="unlistedHelp">
        <quader-data-table [caption]="unlistedCaption()" [columns]="unlistedColumns" [empty]="false" group="bastion-replicas">
          @for (c of unlisted(); track c.replica) {
            <tr>
              <!-- As a replica's row: the address and the version under the name. -->
              <th scope="row" class="wrap-name replica">
                <span translate="no">{{ c.replica }}</span>
                <span class="secondary"
                  ><span class="dot-separated"
                    >@if (c.clientAddress; as v) {<span translate="no"><quader-parts-text [value]="v" [marks]="addressMarks" /></span>}<span>{{ versionOf(c) }}</span></span
                  ></span
                >
              </th>
              <td><quader-time-ago [at]="heard()(c).at" absolute="title" [now]="now()" /></td>
            </tr>
          }
        </quader-data-table>
        @if (readsAudit()) {
          <p class="audit">
            <a routerLink="/admin/audit" [queryParams]="auditQuery()" i18n="@@bastion.earlier.audit">All contacts in the audit log</a>
          </p>
        }
      </quader-disclosure>
    }

    @if (earlierText(); as heading) {
      <quader-disclosure class="beside" data-testid="bastion-earlier" [inline]="true" [heading]="heading" [hint]="earlierNote()" [help]="earlierHelp">
        <quader-data-table [caption]="earlierCaption()" [columns]="earlierColumns" [empty]="false" group="bastion-replicas">
          @for (c of earlier(); track c.replica) {
            <tr>
              <th scope="row" class="wrap-name replica" translate="no">{{ c.replica }}</th>
              <td class="wrap-name" translate="no">{{ c.release }}</td>
              <td><quader-time-ago [at]="heard()(c).at" absolute="title" [now]="now()" /></td>
            </tr>
          }
        </quader-data-table>
        @if (readsAudit()) {
          <p class="audit">
            <a routerLink="/admin/audit" [queryParams]="auditQuery()" i18n="@@bastion.earlier.audit">All contacts in the audit log</a>
          </p>
        }
      </quader-disclosure>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    /* A replica's name (a pod name has up to 63 characters) breaks after its hyphens, an address (IPv6 has 39) after its colons and
       dots (breakParts), and anywhere where a part is still longer than its room, so that no value widens its column. */
    th.replica {
      overflow-wrap: anywhere;
    }
    tr.group-row > th {
      padding-block-start: var(--quader-space-3);
      font-weight: 600;
      overflow-wrap: anywhere;
    }
    .out-of-step {
      color: var(--quader-status-warn);
    }
    .more,
    .audit {
      margin-block: var(--quader-space-3) 0;
    }
    .beside {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class BastionReplicas {
  readonly bastion = input.required<Bastion>();

  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  /** The table's one line where every replica said goodbye or was replaced. */
  protected readonly noneRuns = $localize`:@@bastion.replicas.none-runs:No replica runs now.`;
  protected readonly earlierHelp = $localize`:@@bastion.help.earlier:Replicas that said goodbye or were replaced. Each is kept for 7\u00a0days after it was last heard, and while the Bastion is disabled for as long as it has not confirmed that.`;
  protected readonly notCounted = $localize`:@@bastion.unlisted.note:Not counted`;
  protected readonly unlistedHelp = $localize`:@@bastion.help.unlisted:A contact with a token of this Bastion from an address outside the listed ones. It is in none of the numbers and does not change the Bastion's state. If the address is the Bastion's own, list it. Each is kept for 7\u00a0days after it was last heard.`;
  protected readonly addressMarks = ADDRESS_MARKS;

  /*
   * The table has one form at every width but the narrow one (Q-UI-959): each column declares its least width and its values fit it or
   * break inside it, so the rows stack by the card's width alone, never by a long value.
   */
  protected readonly columns: readonly TableColumn[] = [
    {
      id: 'replica',
      label: $localize`:@@bastion.col.replica:Replica`,
      help: $localize`:@@bastion.help.replica:Under its name: the address the main installation saw it connect from, its version, and what it counts and caches alone.`,
      width: '16rem',
      prefer: true,
    },
    { id: 'time', label: $localize`:@@bastion.col.time:Last contact`, width: '7.5rem' },
  ];
  protected readonly earlierColumns: readonly TableColumn[] = [
    { id: 'replica', label: $localize`:@@bastion.col.replica:Replica`, width: '12rem', prefer: true },
    { id: 'version', label: $localize`:@@bastion.col.version:Version`, width: '6rem' },
    { id: 'time', label: $localize`:@@bastion.col.time:Last contact`, width: '7.5rem' },
  ];
  protected readonly unlistedColumns: readonly TableColumn[] = [
    { id: 'replica', label: $localize`:@@bastion.col.replica:Replica`, width: '16rem', prefer: true },
    { id: 'time', label: $localize`:@@bastion.col.time:Last contact`, width: '7.5rem' },
  ];

  /** The server's time of the read that answered the registration, never the browser's (Q-UI-1701). */
  protected readonly now = computed(() => judgedAt(this.bastion()));
  /** When each replica was last heard, by a contact or a status report (R-BAS-133): the column **Last contact**. */
  protected readonly heard = computed(() => heardAt(this.bastion()));
  protected readonly caption = computed(() => $localize`:@@bastion.contacts-caption:Replicas of ${this.bastion().name}:name:`);
  protected readonly earlierCaption = computed(() => $localize`:@@bastion.earlier.caption:Earlier replicas of ${this.bastion().name}:name:`);

  protected readonly unlistedCaption = computed(() => $localize`:@@bastion.unlisted.caption:Unlisted contacts of ${this.bastion().name}:name:`);

  protected readonly all = signal(false);
  private readonly deployments = computed(() => deployments(this.bastion()));
  protected readonly several = computed(() => this.deployments().length > 1);

  protected readonly groups = computed<ReplicaGroup[]>(() => {
    const b = this.bastion();
    const order = listOrder(outOfStep(b));
    const listed = standing(b.contacts).sort(order);
    const shown = new Set((this.all() ? listed : listed.slice(0, REPLICAS_SHOWN)).map((c) => c.replica));
    const row = this.row();
    return this.deployments()
      .map((deployment) => ({ deployment, rows: deployment.contacts.filter((c) => shown.has(c.replica)).sort(order).map(row) }))
      .filter((g) => g.rows.length > 0);
  });
  private readonly standing = computed(() => standing(this.bastion().contacts).length);
  protected readonly hidden = computed(() => (this.all() ? 0 : Math.max(0, this.standing() - REPLICAS_SHOWN)));
  protected readonly showAllText = computed(() => $localize`:@@bastion.replicas.show-all:Show all ${formatCount(this.standing(), this.locale)}:count:`);

  private readonly row = computed(() => {
    const b = this.bastion();
    const step = outOfStep(b);
    const heard = this.heard();
    const own = ownFigures(deploymentStates(b, this.now()), b.limits.throughput.bytesPerSecond, this.locale);
    return (contact: BastionContact): ReplicaRow => {
      const s = step(contact);
      const at = heard(contact).at;
      const holds = own.get(contact.replica);
      const warnings: string[] = [];
      if (s.behind) warnings.push($localize`:@@bastion.replica.behind:older configuration`);
      if (s.silent) warnings.push($localize`:@@bastion.replica.silent:not heard for ${sinceText(at, this.now(), this.locale)}:duration:`);
      const state = holds?.state ?? null;
      return {
        contact,
        at,
        version: s.others
          ? $localize`:@@bastion.replica.version-differs:Version ${contact.release}:release:, the others ${s.others}:others:`
          : this.versionOf(contact),
        versionWarns: s.others !== '',
        warnings,
        figures: state ? [...(state.alone ? [$localize`:@@bastion.replica.alone:counts alone`] : []), state.limited, state.blocked] : [],
        rate: state ? this.rate(rateText(state.rate, this.locale)) : null,
        cache: holds?.cache ?? null,
      };
    };
  });

  /** A rate says by itself neither of what nor from where (R-UI-300). */
  private rate(text: string): Figure {
    return { text, tip: $localize`:@@bastion.replica.rate-tip:Read now from the main installation and the object store: ${text}:rate:` };
  }

  /** "pkgs-eu.example.com · 2 replicas": the head of a deployment's rows. */
  protected groupLabel(d: Deployment): string {
    const host = d.host || $localize`:@@bastion.replicas.no-base-url:No base URL reported`;
    return d.contacts.length === 1
      ? $localize`:@@bastion.replicas.group-one:${host}:host: · 1\u00a0replica`
      : $localize`:@@bastion.replicas.group:${host}:host: · ${d.contacts.length}:count:\u00a0replicas`;
  }

  protected versionOf(contact: BastionContact): string {
    return $localize`:@@bastion.replica.version:Version ${contact.release}:release:`;
  }

  /** The contacts from outside the listed networks, the 20 heard last, the newest first. */
  protected readonly unlisted = computed(() => this.lastHeard('unlisted'));
  /** "1 unlisted contact", with those the list leaves out; empty for none, and then there is no line. */
  protected readonly unlistedText = computed(() => unlistedText(this.bastion().contacts.filter((c) => c.presence === 'unlisted').length, this.locale));

  /** The contacts of one presence, the 20 heard last, the newest first. */
  private lastHeard(presence: BastionContact['presence']): BastionContact[] {
    const heard = this.heard();
    return this.bastion()
      .contacts.filter((c) => c.presence === presence)
      .sort((a, b) => heard(b).ms - heard(a).ms)
      .slice(0, REPLICAS_SHOWN);
  }

  /** The earlier replicas the registration names, the 20 heard last (R-BAS-010), the newest first. */
  protected readonly earlier = computed(() => this.lastHeard('earlier'));
  /** "14 earlier replicas", with those the list leaves out; empty for none, and then there is no line. */
  protected readonly earlierText = computed(() => {
    const n = this.bastion().earlierReplicas?.count ?? 0;
    if (n === 0) return '';
    return n === 1 ? $localize`:@@bastion.earlier.heading-one:1\u00a0earlier replica` : $localize`:@@bastion.earlier.heading:${formatCount(n, this.locale)}:count:\u00a0earlier replicas`;
  });
  protected readonly earlierNote = computed(() => {
    const e = this.bastion().earlierReplicas;
    if (!e) return '';
    const [from, to] = [formatTime(e.from, { part: 'date' }), formatTime(e.to, { part: 'date' })];
    return from === to ? $localize`:@@bastion.earlier.on:Last heard ${to}:to:` : $localize`:@@bastion.earlier.span:Last heard ${from}:from: to ${to}:to:`;
  });
  protected readonly readsAudit = computed(() => this.session.has(AUDIT_CAPABILITY));
  protected readonly auditQuery = computed(() => ({ action: 'bastion.contact', resourceType: 'bastion', resourceId: this.bastion().id }));
}
