import { Component, computed, inject, input, linkedSignal, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Bastion, BastionHandoverFailure, BastionsApi } from '../../api/bastions-api';
import { DownloadLinkConnection, DownloadLinkReason } from '../../api/download-links-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Setting } from '../../shared/ui/setting';
import { standing } from './presence';
import { Switch } from '../../shared/ui/switch';
import { linkCheckClause } from '../../shared/link-check';
import { formatTime } from '../../shared/time-format';
import { ValueText, ValueTextView, joinValueTexts, valueText } from '../../shared/value-list';

/**
 * Why a Bastion cannot read a connection's files from the object store, as the clause of its line (storage.md R-STOR-096): the
 * reasons of `handoverReasons`, which never name `encrypted`, since an encrypted connection's files are read with each file's key
 * (R-STOR-095, Q-BAS-300).
 */
export function handoverReasonText(reason: DownloadLinkReason): ValueText {
  const detail = reason.code === 'link_check_failed' ? linkCheckClause(reason) : (reason.detail ?? '');
  switch (reason.code) {
    case 'not_https':
      return valueText(() => $localize`:@@bastion.handover.reason.not-https:its address does not use https`);
    case 'quader_host':
      return valueText((host) => $localize`:@@bastion.handover.reason.quader-host:its address lies under ${host}:host:, an address of Quader`, detail);
    default:
      return valueText(() => $localize`:@@bastion.handover.reason.link-check:its object store did not answer a test link as expected (${detail}:detail:)`);
  }
}

/** The line of a connection whose files a Bastion gets through the main installation, with its reasons; a host is a marked value. */
function lineOf(name: string, reasons: readonly ValueText[]): ValueText {
  if (reasons.length === 0) {
    return valueText(() => $localize`:@@bastion.handover.line-plain:Files of ${name}:name: still come through the main installation.`);
  }
  return valueText(
    (why) => $localize`:@@bastion.handover.line:Files of ${name}:name: still come through the main installation: ${why}:reasons:.`,
    joinValueTexts(reasons, '; '),
  );
}

/** A connection's last failure as a replica reported it, with the replica's name. */
interface ReportedFailure extends BastionHandoverFailure {
  readonly replica: string;
}

/** What the replicas reported of one connection (R-BAS-075): the newest read of any replica and the newest failure of any replica. */
interface ConnectionReport {
  lastRead: string | null;
  failure: ReportedFailure | null;
}

/** The reports of each connection by the replicas that run or are silent, by its id: what a Bastion read, not what the main installation can sign. */
function reportsOf(status: Bastion['status']): Map<string, ConnectionReport> {
  const out = new Map<string, ConnectionReport>();
  for (const s of standing(status)) {
    for (const h of s.handovers ?? []) {
      const r = out.get(h.connection) ?? { lastRead: null, failure: null };
      if (h.lastRead && (!r.lastRead || Date.parse(h.lastRead) > Date.parse(r.lastRead))) r.lastRead = h.lastRead;
      if (h.failure && (!r.failure || Date.parse(h.failure.at) > Date.parse(r.failure.at))) r.failure = { ...h.failure, replica: s.replica };
      out.set(h.connection, r);
    }
  }
  return out;
}

/**
 * How one connection's handovers went (R-BAS-075): `failing` while a replica's last failure is newer than every read,
 * `working` after a read, `untried` while no replica read from it or failed; `unusable` where the main installation cannot hand its
 * files over at all (R-STOR-096); `none` where the viewer cannot list the connections and no replica reported one.
 */
export type HandoverRowKind = 'unusable' | 'failing' | 'working' | 'untried' | 'none';

/** One line under the switch: a connection's state in a sentence; `warn` draws it in the warning colour with its icon. */
export interface HandoverRow {
  readonly connection: string;
  readonly kind: HandoverRowKind;
  readonly warn: boolean;
  readonly text: ValueText;
}

const at = (time: string): string => formatTime(time, { part: 'datetime' });

function failureText(name: string, f: ReportedFailure, lastRead: string | null): ValueText {
  const when = at(f.at);
  const reason = f.reason;
  let sentence: ValueText;
  switch (f.outcome) {
    case 'continued':
      sentence = valueText(
        (replica) =>
          $localize`:@@bastion.handover.continued:A read of ${name}:name: from the object store broke off on ${replica}:replica: at ${when}:time: and finished through the main installation: ${reason}:reason:.`,
        f.replica,
      );
      break;
    case 'refused':
      sentence = valueText(
        (replica) =>
          $localize`:@@bastion.handover.refused:A read of ${name}:name: from the object store was refused on ${replica}:replica: at ${when}:time:: ${reason}:reason:.`,
        f.replica,
      );
      break;
    default:
      sentence = valueText(
        (replica) =>
          $localize`:@@bastion.handover.fallback:Files of ${name}:name: came through the main installation on ${replica}:replica: at ${when}:time:: ${reason}:reason:.`,
        f.replica,
      );
  }
  const read = lastRead
    ? valueText(() => $localize`:@@bastion.handover.last-read:Last read from the object store at ${at(lastRead)}:time:.`)
    : valueText(() => $localize`:@@bastion.handover.never-read:No read from the object store yet.`);
  return joinValueTexts([sentence, read], ' ');
}

function rowOf(name: string, report: ConnectionReport | undefined): HandoverRow {
  const r = report ?? { lastRead: null, failure: null };
  if (r.failure && (!r.lastRead || Date.parse(r.failure.at) > Date.parse(r.lastRead))) {
    return { connection: name, kind: 'failing', warn: true, text: failureText(name, r.failure, r.lastRead) };
  }
  if (r.lastRead) {
    const when = at(r.lastRead);
    return {
      connection: name,
      kind: 'working',
      warn: false,
      text: valueText(() => $localize`:@@bastion.handover.working:Files of ${name}:name: come from the object store. Last read at ${when}:time:.`),
    };
  }
  return {
    connection: name,
    kind: 'untried',
    warn: false,
    text: valueText(() => $localize`:@@bastion.handover.untried:Files of ${name}:name: have not been read from the object store yet.`),
  };
}

/**
 * The lines under a card's switch while its direct reads are on (R-BAS-071, R-BAS-075): for each connection of the settings'
 * answer, in its order, the reasons where the main installation cannot hand its files over (Q-BAS-295; a plain and an encrypted
 * connection alike, by `handoverUsable` and `handoverReasons`, since an encrypted one's files are read with each file's key, Q-BAS-300),
 * and otherwise what the
 * Bastion's replicas reported reading from it: working with the time of the last read, failing with the outcome, the replica, the time
 * and the reason (the store's status stands in it), or not read yet; then each connection a replica reported that the answer does not
 * name. Without the answer (`connections` null, the viewer lacks `settings:read`) the reported connections alone, and where no replica
 * reported one a line that nothing was read yet: an empty card never reads as working.
 */
export function handoverRows(status: Bastion['status'], connections: readonly DownloadLinkConnection[] | null): HandoverRow[] {
  const reports = reportsOf(status);
  const rows: HandoverRow[] = [];
  for (const c of connections ?? []) {
    if (!c.handoverUsable) {
      rows.push({ connection: c.name, kind: 'unusable', warn: true, text: lineOf(c.name, c.handoverReasons.map(handoverReasonText)) });
    } else {
      rows.push(rowOf(c.name, reports.get(c.name)));
    }
  }
  const named = new Set((connections ?? []).map((c) => c.name));
  for (const name of [...reports.keys()].filter((n) => !named.has(n)).sort()) {
    rows.push(rowOf(name, reports.get(name)));
  }
  if (rows.length === 0 && !connections) {
    rows.push({
      connection: '',
      kind: 'none',
      warn: false,
      text: valueText(() => $localize`:@@bastion.handover.none:No replica of this Bastion has read a file from the object store yet.`),
    });
  }
  return rows;
}

/**
 * The row **Direct reads from the object store** of a registration's card (R-BAS-071, the handover per blob; R-UI-240, Q-UI-1621): a
 * setting row whose help stands behind the info sign after its name (R-UI-267). Visible stays what leaves for the DMZ: while a connection
 * is encrypted, one muted line under the switch says that the Bastion is handed each file's key. Who may change a registration
 * (`endpoints:write`) switches it, which reads the registration for its `ETag` (the list carries none) and sends the merge patch
 * `{"handover": …}` with it; a refusal, the `412` of a change made in between included, stands under the row and the switch keeps the
 * state the server has. Who may only read sees the word **On** or **Off** in the switch's place (Q-UI-960 for a row).
 * While it is on, one line per connection says how its direct reads go ([handoverRows]): a warning where the main installation
 * cannot hand its files over (Q-BAS-295, Q-BAS-300) or where a replica's last handover of it failed, a plain line where a replica read
 * from it or none tried yet; a warning brings one link to the storage settings, where its address and test link stand. `connections`
 * is the answer of `GET /api/v1/download-links/settings`, null where the viewer may not read it, so only the connections the replicas
 * reported are named.
 */
@Component({
  selector: 'quader-bastion-handover',
  imports: [ErrorNotice, RouterLink, Setting, Switch, ValueTextView],
  template: `
    <quader-setting label="Direct reads from the object store" i18n-label="@@bastion.handover.heading" [help]="help" data-testid="bastion-handover-row">
      @if (canWrite()) {
        <quader-switch [checked]="on()" [label]="switchLabel()" [busy]="busy()" [describedBy]="keys() ? keysId() : null" (checkedChange)="set($event)" />
      } @else {
        <span data-testid="bastion-handover-state">{{ on() ? onWord : offWord }}</span>
      }
      @if (keys()) {
        <!-- A key that leaves for the DMZ is read before switching (R-UI-267): one line, while an encrypted connection exists. -->
        <p below class="hint below" [id]="keysId()" data-testid="bastion-handover-keys" i18n="@@bastion.handover.keys">
          Hands this Bastion the key of each file it reads from an encrypted connection.
        </p>
      }
    </quader-setting>
    @if (error(); as e) {
      <quader-error-notice [error]="e" />
    }
    @if (rows().length > 0) {
      <div class="reasons" data-testid="bastion-handover-reasons">
        @for (l of rows(); track l.connection) {
          @if (l.warn) {
            <p class="hint warn line" data-testid="bastion-handover-line" [attr.data-kind]="l.kind">
              <span class="material-icons inline" aria-hidden="true">warning</span><span><quader-value-text [text]="l.text" /></span>
            </p>
          } @else {
            <p class="hint line" data-testid="bastion-handover-line" [attr.data-kind]="l.kind"><quader-value-text [text]="l.text" /></p>
          }
        }
        @if (warns()) {
          <p class="hint line">
            <a routerLink="/admin/settings/storage" fragment="details" i18n="@@bastion.handover.settings">Public addresses in the storage settings</a>
          </p>
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .below {
      margin: 0;
    }
    /* A warning of the row spans the measure from the label's column. */
    .line {
      max-inline-size: var(--quader-settings-measure);
      margin-block: var(--quader-space-1);
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-2);
    }
  `,
})
export class BastionHandover {
  readonly bastion = input.required<Bastion>();
  /** The connections' states of `GET /api/v1/download-links/settings`; null where they were not read. */
  readonly connections = input<readonly DownloadLinkConnection[] | null>(null);
  /** The registration changed: the page reads the list again. */
  readonly changed = output<void>();

  private readonly api = inject(BastionsApi);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);

  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The state the server answered last; it follows the list's registration whenever that is read again. */
  protected readonly on = linkedSignal(() => this.bastion().switches.handover);

  protected readonly canWrite = computed(() => this.session.has('endpoints:write'));
  protected readonly keysId = computed(() => `bastion-handover-keys-${this.bastion().name}`);
  protected readonly help = $localize`:@@bastion.help.handover:Large files go from the object store to this Bastion by a link per file. The main installation still decides and counts every download.`;
  protected readonly onWord = $localize`:@@switch.on:On`;
  protected readonly offWord = $localize`:@@switch.off:Off`;
  /** An encrypted connection exists, so the direct reads hand the Bastion each file's key (R-STOR-095, Q-BAS-300). */
  protected readonly keys = computed(() => (this.connections() ?? []).some((c) => c.encrypted));
  protected readonly switchLabel = computed(
    () => $localize`:@@bastion.handover.switch-label:Direct reads from the object store for ${this.bastion().name}:name:`,
  );
  /** The connections' lines while the direct reads are on: what the replicas read, failed or never tried, per connection. */
  protected readonly rows = computed(() => (this.on() ? handoverRows(this.bastion().status, this.connections()) : []));
  /** A line warns: the link to the storage settings, where a connection's address and test link stand, follows. */
  protected readonly warns = computed(() => this.rows().some((r) => r.warn));

  protected async set(handover: boolean): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const name = this.bastion().name;
      const { etag } = await this.api.get(name);
      const { value } = await this.api.setHandover(name, handover, etag);
      this.on.set(value.switches.handover);
      this.notifier.status(
        value.switches.handover
          ? $localize`:@@bastion.handover.on-done:Direct reads from the object store switched on.`
          : $localize`:@@bastion.handover.off-done:Direct reads from the object store switched off.`,
      );
      this.changed.emit();
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
