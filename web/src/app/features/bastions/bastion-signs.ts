import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Bastion, BastionSign } from '../../api/bastions-api';
import { AUDIT_CAPABILITY } from '../../core/navigation';
import { SessionStore } from '../../core/session-store';
import { formatDuration } from '../../shared/access/duration';
import { ADDRESS_MARKS, NAME_MARKS, PartsText } from '../../shared/break-parts';
import { formatCount } from '../../shared/format-count';
import { formatTime, isToday } from '../../shared/time-format';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Help } from '../../shared/ui/help';
import { TimeAgo } from '../../shared/ui/time-ago';
import { Unavailable } from '../../shared/ui/unavailable';
import { formatBytes } from '../limits/limit-text';
import { BastionEgress } from './bastion-egress';
import { signTone } from './bastion-fold';
import { judgedAt, megabytesPerSecond } from './bastion-state';
import { signedAddress } from './egress';

type Seen = BastionSign['seen'];
type Family = NonNullable<Seen['family']>;
type Switch = NonNullable<Seen['switch']>;
type Measure = NonNullable<Seen['measure']>;

/** What of a sign its sentence and what helps depend on. */
type Said = Pick<BastionSign, 'rule' | 'seen'>;

/** What a sign's rule says, one sentence whose "It" is the Bastion (R-BAS-9350). A rule without one does not compile. */
export function signSentence(sign: Said): string {
  switch (sign.rule) {
    case 'forbidden_call':
      return $localize`:@@bastion.sign.forbidden-call:It made a call that no Bastion makes.`;
    case 'token_elsewhere':
      return $localize`:@@bastion.sign.token-elsewhere:Its token was used as an ordinary credential.`;
    case 'no_handshake':
      return $localize`:@@bastion.sign.no-handshake:Something works with its token that never introduced itself.`;
    case 'switched_off':
      return $localize`:@@bastion.sign.switched-off:It keeps using what was switched off.`;
    case 'over_limits':
      return $localize`:@@bastion.sign.over-limits:It takes more than its limits allow.`;
    case 'over_throughput':
      return $localize`:@@bastion.sign.over-throughput:More is sent to it than its throughput allows.`;
    case 'checks_refused':
      return $localize`:@@bastion.sign.checks-refused:It asks about credentials that this installation does not know.`;
    case 'address':
      return sign.seen.what === 'second'
        ? $localize`:@@bastion.sign.address-second:It connects from an address that is not listed, while others of its calls still come from listed ones.`
        : $localize`:@@bastion.sign.address-moved:It connects from an address that is not listed.`;
    case 'names_walked':
      return $localize`:@@bastion.sign.names-walked:Somebody searches for repositories through it.`;
    case 'credentials_tried':
      return $localize`:@@bastion.sign.credentials-tried:Somebody tries credentials through it.`;
  }
}

/** What helps against a rule's sign, a few short sentences. */
export function signRemedy(sign: Said): string {
  switch (sign.rule) {
    case 'forbidden_call':
      return $localize`:@@bastion.sign.forbidden-call.help:If nobody was testing: disable it, rotate its token, invalidate the old one and rebuild its pods.`;
    case 'token_elsewhere':
      return $localize`:@@bastion.sign.token-elsewhere.help:Was it you, trying the token by hand? If not, rotate it and invalidate the old one.`;
    case 'no_handshake':
      return $localize`:@@bastion.sign.no-handshake.help:Compare the name under Details with your pods. If it is none of them, rotate the token and invalidate the old one.`;
    case 'switched_off':
      return $localize`:@@bastion.sign.switched-off.help:The main installation refuses it. Check that the pods run the release you installed.`;
    case 'over_limits':
      return $localize`:@@bastion.sign.over-limits.help:Does it run more replicas than bastion.replicas says, or did it restart several times within the hour? If neither, check that its pods run the release you installed.`;
    case 'over_throughput':
      return $localize`:@@bastion.sign.over-throughput.help:Downloads that were broken off count with everything that was sent for them. Look at the addresses it blocks and at its flood protection. If that does not explain it, check that its pods run the release you installed.`;
    case 'checks_refused':
      return $localize`:@@bastion.sign.checks-refused.help:A healthy Bastion asks only about credentials that were just accepted. Was a token deleted just now? If not, rotate its token, invalidate the old one and check its pods.`;
    case 'address':
      return sign.seen.what === 'second'
        ? $localize`:@@bastion.sign.address-second.help:Is it a second way out of your network? Then add it. If you do not know the address, the token may be in use at a second place: rotate it and invalidate the old one.`
        : $localize`:@@bastion.sign.address-moved.help:Its network may have changed. If you know the address, add it; until then all its callers share one budget and one block. If you do not know it, rotate its token and invalidate the old one.`;
    case 'names_walked':
      return $localize`:@@bastion.sign.names-walked.help:Clients that ask for repositories this Bastion does not distribute count as well: was a project taken from it, or is a client pointed at the wrong address? If not, look at the addresses it blocks and at its flood protection. Disabling it would lock out every client.`;
    case 'credentials_tried':
      return $localize`:@@bastion.sign.attack.help:Look at the addresses it blocks and at its flood protection. Disabling it would lock out every client.`;
  }
}

/** What was seen: a sentence, or a method with the pattern of a route, which is shown as code and is no path of a request. */
export interface SeenText {
  readonly text: string;
  readonly route?: string;
}

/** What the first call of a sign showed; null where the sign does not say it. */
export function seenText(sign: BastionSign, now: number, locale: string): SeenText | null {
  const s = sign.seen;
  const text = (t: string | null): SeenText | null => (t === null ? null : { text: t });
  switch (sign.rule) {
    case 'forbidden_call':
      return text(callText(s));
    case 'token_elsewhere':
      // The pattern of a route of the API begins with its method, a format's is the address alone: the method of the call stands before
      // either, once.
      return s.route ? { text: s.method === undefined || s.method === 'OTHER' ? '' : s.method, route: s.route.replace(/^[A-Z]+ +/, '') } : null;
    case 'no_handshake':
      if (s.names) {
        // The main installation stops counting right above its bound: "more than" the last number below it holds either way.
        return text($localize`:@@bastion.sign.seen.names:more than ${formatCount(s.names - 1, locale)}:count:\u00a0names within an hour`);
      }
      return text(s.calls ? $localize`:@@bastion.sign.seen.calls:${requests(s.calls, locale)}:requests: under this name` : null);
    case 'switched_off':
      return text(s.switch && s.calls && sign.expected.since ? offText(s.switch, requests(s.calls, locale), moment(sign.expected.since, now)) : null);
    case 'over_limits':
    case 'over_throughput':
      return text(s.measure && s.value ? takenText(s.measure, s.value, locale) : null);
    case 'checks_refused':
      return text(
        s.value && s.checks
          ? $localize`:@@bastion.sign.seen.checks:${formatCount(s.value, locale)}:unknown: of ${formatCount(s.checks, locale)}:checks:\u00a0questions about credentials named one that this installation does not know, within 10\u00a0minutes`
          : null,
      );
    case 'address': {
      if (!s.unlisted) return null;
      const calls = s.unlisted === 1 ? $localize`:@@bastion.sign.calls-one:1\u00a0call` : $localize`:@@bastion.sign.calls:${formatCount(s.unlisted, locale)}:count:\u00a0calls`;
      return text(
        s.listed
          ? $localize`:@@bastion.sign.seen.address-second:${calls}:calls: from an address that is not listed, ${formatCount(s.listed, locale)}:listed: from listed ones, within 10\u00a0minutes`
          : $localize`:@@bastion.sign.seen.address-moved:${calls}:calls: from an address that is not listed, none from listed ones, within 10\u00a0minutes`,
      );
    }
    case 'names_walked':
      return text(
        s.value ? $localize`:@@bastion.sign.seen.names-walked:${formatCount(s.value, locale)}:count:\u00a0names of repositories that it does not distribute, within 10\u00a0minutes` : null,
      );
    case 'credentials_tried':
      return text(s.value ? $localize`:@@bastion.sign.seen.credentials:${formatCount(s.value, locale)}:count:\u00a0requests with a refused sign-in within 10\u00a0minutes` : null);
  }
}

/** What a healthy Bastion does instead; null where the sign does not say it. */
export function expectedText(sign: BastionSign, locale: string): string | null {
  switch (sign.rule) {
    case 'forbidden_call':
      return sign.seen.what === 'credential' || sign.seen.what === 'checkCredential'
        ? $localize`:@@bastion.sign.expected.credential:a client's token or none`
        : $localize`:@@bastion.sign.expected.release:only what the Bastion's own release would pass on`;
    case 'token_elsewhere':
      return $localize`:@@bastion.sign.expected.token:only calls of the Bastion interface and passed-on requests`;
    case 'no_handshake': {
      const every = sign.expected.handshakeWithinSeconds;
      if (!every) return null;
      return every === 60
        ? $localize`:@@bastion.sign.expected.handshake-minute:a handshake at least every minute`
        : $localize`:@@bastion.sign.expected.handshake:a handshake at least every ${formatDuration(every, locale)}:duration:`;
    }
    case 'switched_off': {
      const within = sign.expected.withinSeconds;
      return within ? $localize`:@@bastion.sign.expected.off:none after ${formatDuration(within, locale)}:duration:` : null;
    }
    case 'over_limits':
    case 'over_throughput': {
      const { figure, perSecond } = sign.expected;
      return sign.seen.measure && figure ? allowedText(sign.seen.measure, figure, perSecond, locale) : null;
    }
    case 'checks_refused':
      return $localize`:@@bastion.sign.expected.checks:almost none: it asks only about credentials that were just accepted`;
    case 'address':
      return $localize`:@@bastion.sign.expected.address:only calls from the listed addresses`;
    case 'names_walked':
    case 'credentials_tried': {
      const most = sign.expected.threshold;
      return most ? $localize`:@@bastion.sign.expected.at-most:at most ${formatCount(most, locale)}:count:` : null;
    }
  }
}

/** What the Bastion took in a time window, over all its replicas. */
function takenText(measure: Measure, value: number, locale: string): string {
  const count = formatCount(value, locale);
  switch (measure) {
    case 'anon5m':
      return $localize`:@@bastion.sign.seen.anon-5m:${count}:count:\u00a0requests without a sign-in within 5\u00a0minutes`;
    case 'anon1h':
      return $localize`:@@bastion.sign.seen.anon-1h:${count}:count:\u00a0requests without a sign-in within an hour`;
    case 'bytes10m':
      return $localize`:@@bastion.sign.seen.bytes-10m:${formatBytes(value, locale)}:size: sent to it within 10\u00a0minutes`;
    case 'flights5m':
      return $localize`:@@bastion.sign.seen.flights-5m:${count}:count:\u00a0requests at the same time, on average over 5\u00a0minutes`;
  }
}

/** What its limits allowed in that time, with the figure the card's own field shows; null where a figure a second is missing. */
function allowedText(measure: Measure, figure: number, perSecond: number | undefined, locale: string): string | null {
  const count = formatCount(figure, locale);
  switch (measure) {
    case 'anon5m':
      return perSecond ? $localize`:@@bastion.sign.expected.anon-5m:at most ${count}:count: at the configured ${formatCount(perSecond, locale)}:rate: a second` : null;
    case 'anon1h':
      return $localize`:@@bastion.sign.expected.anon-1h:at most ${count}:count: an hour, as configured`;
    case 'bytes10m':
      return perSecond
        ? $localize`:@@bastion.sign.expected.bytes-10m:about ${formatBytes(figure, locale)}:size: at the configured ${megabytesPerSecond(perSecond, locale)}:rate:`
        : null;
    case 'flights5m':
      return $localize`:@@bastion.sign.expected.flights-5m:at most ${count}:count:, as configured`;
  }
}

/** What of a forbidden call no Bastion sends. */
function callText(s: Seen): string | null {
  switch (s.what) {
    case undefined:
      return null;
    case 'path':
    case 'method': {
      if (!s.method || !s.family) return null;
      const where = familyText(s.family);
      return s.method === 'OTHER'
        ? $localize`:@@bastion.sign.seen.call-other:a request with an unknown method ${where}:where:`
        : $localize`:@@bastion.sign.seen.call:a request with the method ${s.method}:method: ${where}:where:`;
    }
    case 'interfaceRoute':
    case 'interfaceMethod':
      return $localize`:@@bastion.sign.seen.interface:a call of the Bastion interface that it does not have`;
    case 'credential':
      return $localize`:@@bastion.sign.seen.credential:a session or an API key on a passed-on request`;
    case 'checkCredential':
      return $localize`:@@bastion.sign.seen.check:a question about a value that is no token of a client`;
    case 'second':
    case 'moved':
      return null; // of an address, not of a call
  }
}

/** Where a call went, with its preposition: each language puts the place into its own case. */
function familyText(family: Family): string {
  switch (family) {
    case 'api':
      return $localize`:@@bastion.sign.family.api:to package or API addresses`;
    case 'files':
      return $localize`:@@bastion.sign.family.files:to file addresses`;
    case 'registry':
      return $localize`:@@bastion.sign.family.registry:to the registry`;
    case 'link':
      return $localize`:@@bastion.sign.family.link:to a download link`;
    case 'interface':
      return $localize`:@@bastion.sign.family.interface:to the Bastion interface`;
    case 'other':
      return $localize`:@@bastion.sign.family.other:to another address`;
  }
}

/** The use of what was switched off, since when. */
function offText(what: Switch, calls: string, at: string): string {
  switch (what) {
    case 'disabled':
      return $localize`:@@bastion.sign.seen.disabled:${calls}:requests: after it was disabled ${at}:moment:`;
    case 'gui':
      return $localize`:@@bastion.sign.seen.gui:${calls}:requests: after its web interface was switched off ${at}:moment:`;
    case 'docs':
      return $localize`:@@bastion.sign.seen.docs:${calls}:requests: after its documentation was switched off ${at}:moment:`;
    case 'handover':
      return $localize`:@@bastion.sign.seen.handover:${calls}:requests: after its direct reads were switched off ${at}:moment:`;
  }
}

function requests(n: number, locale: string): string {
  return n === 1 ? $localize`:@@bastion.sign.requests-one:1\u00a0request` : $localize`:@@bastion.sign.requests:${formatCount(n, locale)}:count:\u00a0requests`;
}

/** A moment inside a sentence: "at 13:58" of the reader's today, "on 28.12.2026 (Mon.) at 13:58" of another day. */
function moment(iso: string, now: number): string {
  const time = formatTime(iso, { part: 'minutes' });
  return isToday(iso, { now })
    ? $localize`:@@bastion.sign.moment.today:at ${time}:time:`
    : $localize`:@@bastion.sign.moment.day:on ${formatTime(iso, { part: 'date' })}:date: at ${time}:time:`;
}

/** Since when a sign goes on: the time of the reader's today, with its date on another day. */
function sinceMoment(iso: string, now: number): string {
  return formatTime(iso, { part: isToday(iso, { now }) ? 'minutes' : 'stamp', now });
}

/** The minute a time lies in, as the audit log's drawer writes the start of a range of its own: in the browser's zone. */
function rangeStart(iso: string): string {
  const at = new Date(iso);
  return new Date(at.getTime() - at.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

/**
 * The open signs of a Bastion's registration (R-BAS-9350, R-UI-240, Q-UI-94880), first on its open card: one block per sign in the order
 * of the API, with what happened, how often, what helps, **Acknowledge** and, behind **Details**, what was seen and expected, the replica,
 * the address and the way to the audit log. The sign `address` offers **Add <address>** as well, a sign of what passes through the Bastion
 * the way to its blocked addresses. Under the blocks stand **Disable…** and **Rotate token** once, while a sign no healthy Bastion
 * causes is open; both are the card's own acts. Nothing at all without a sign. The replica's name, the address and the route are bound as
 * text: the caller chose the name.
 */
@Component({
  selector: 'quader-bastion-signs',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [BastionEgress, Busy, Disclosure, Help, PartsText, RouterLink, TimeAgo, Unavailable],
  template: `
    @if (blocks().length > 0) {
      <section [attr.aria-labelledby]="headingId()" data-testid="bastion-signs">
        <h3 [id]="headingId()"><span class="help-anchor">{{ heading }}</span><quader-help [text]="help" [about]="heading" /></h3>
        <ul>
          @for (b of blocks(); track b.sign.rule) {
            <li class="sign" [class.tone-bad]="b.tone === 'bad'" data-testid="bastion-sign">
              @if (b.sign.kind === 'through') {
                <p i18n="@@bastion.sign.through-note">This can come from a client outside. The Bastion itself need not be the cause.</p>
              }
              <p class="what"><span class="material-icons" aria-hidden="true">{{ b.tone === 'bad' ? 'error' : 'warning' }}</span><span>{{ b.sentence }}</span></p>
              @if (b.sign.count === 1) {
                <p class="often" i18n="@@bastion.sign.once">Once, <quader-time-ago [at]="b.sign.lastAt" absolute="title" [now]="now()" /></p>
              } @else if (b.windows) {
                <p class="often" i18n="@@bastion.sign.windows"
                  >In {{ b.count }}&nbsp;time windows since <time [attr.datetime]="b.sign.firstAt" [attr.title]="b.firstTitle">{{ b.since }}</time>, most recently <quader-time-ago [at]="b.sign.lastAt" absolute="title" [now]="now()" /></p
                >
              } @else {
                <p class="often" i18n="@@bastion.sign.times"
                  >{{ b.count }}&nbsp;times since <time [attr.datetime]="b.sign.firstAt" [attr.title]="b.firstTitle">{{ b.since }}</time>, most recently <quader-time-ago [at]="b.sign.lastAt" absolute="title" [now]="now()" /></p
                >
              }
              <p>{{ b.remedy }}</p>
              @if (b.blocks && readsLimits()) {
                <p><a [routerLink]="blocksLink()" data-testid="bastion-sign-blocks" i18n="@@bastion.sign.blocks">Blocked addresses</a></p>
              }
              @if (canWrite()) {
                <div class="own">
                  @if (b.add; as address) {
                    <quader-bastion-egress part="offer" data-testid="bastion-sign-add" [bastion]="bastion()" [address]="address" (changed)="changed.emit()" />
                  }
                  <button class="btn btn-default" type="button" data-testid="bastion-sign-acknowledge" [disabled]="busy()" [quaderBusy]="busy()" (click)="acknowledge.emit(b.sign)">
                    <ng-container i18n="@@bastion.sign.acknowledge">Acknowledge</ng-container>
                    <span class="visually-hidden"> {{ b.sentence }}</span>
                  </button>
                </div>
              }
              <quader-disclosure [inline]="true" heading="Details" i18n-heading="@@bastion.sign.details">
                <dl class="facts">
                  @if (b.seen; as seen) {
                    <dt i18n="@@bastion.sign.seen">Seen</dt>
                    <dd data-testid="bastion-sign-seen">
                      @if (seen.route; as route) {
                        <code translate="no">@if (seen.text) {{{ seen.text }}&ngsp;}<quader-parts-text [value]="route" [marks]="nameMarks" /></code>
                      } @else {
                        {{ seen.text }}
                      }
                    </dd>
                  }
                  @if (b.expected; as expected) {
                    <dt i18n="@@bastion.sign.expected">Expected</dt>
                    <dd data-testid="bastion-sign-expected">
                      {{ expected }}
                      @if (b.reserve) {
                        <p class="reserve" i18n="@@bastion.sign.reserve">A sign opens above twice the figure and a reserve.</p>
                      }
                    </dd>
                  }
                  @if (b.sign.replica; as replica) {
                    <dt i18n="@@bastion.sign.replica">Replica</dt>
                    <dd translate="no"><quader-parts-text [value]="replica" [marks]="nameMarks" /></dd>
                  }
                  @if (b.sign.address; as address) {
                    <dt i18n="@@bastion.sign.address">Address</dt>
                    <dd translate="no"><quader-parts-text [value]="address" [marks]="addressMarks" /></dd>
                  }
                </dl>
                @if (readsAudit()) {
                  <p class="audit"><a routerLink="/admin/audit" [queryParams]="b.audit" i18n="@@bastion.sign.audit">Audit log of this Bastion</a></p>
                }
              </quader-disclosure>
            </li>
          }
        </ul>
        @if (offersActs()) {
          <!-- The card's own acts, once under every block (Q-UI-94880): their dialogs are the head's and the section Tokens'. -->
          <div class="acts" data-testid="bastion-sign-acts">
            @if (!bastion().disabled) {
              <button class="btn btn-default" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="disable.emit()">
                <ng-container i18n="@@bastion.disable">Disable…</ng-container>
                <span class="visually-hidden" translate="no"> {{ bastion().name }}</span>
              </button>
            }
            <button
              class="btn btn-default"
              type="button"
              [disabled]="busy()"
              [quaderBusy]="busy()"
              [quaderUnavailable]="bastion().declared ? rotateReason() : ''"
              (click)="rotate.emit()"
            >
              @if (bastion().tokens.length > 0) {
                <ng-container i18n="@@bastion.token.rotate">Rotate token</ng-container>
              } @else {
                <ng-container i18n="@@bastion.token.issue">Issue token</ng-container>
              }
              <span class="visually-hidden" translate="no"> {{ bastion().name }}</span>
            </button>
          </div>
        }
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    section {
      margin-block-start: var(--quader-space-3);
      max-inline-size: var(--quader-settings-measure);
    }
    /* A heading of the card's body, as **Limits**. */
    h3 {
      margin: 0;
    }
    ul {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-4);
      margin: var(--quader-space-3) 0 0;
      padding: 0;
      list-style: none;
    }
    /* A block is its line at the start in the tone's colour, no box inside the card's box. */
    .sign {
      --sign-tone: var(--quader-status-warn);
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-2);
      min-inline-size: 0;
      padding-inline-start: var(--quader-space-3);
      border-inline-start: 3px solid var(--sign-tone);
    }
    .sign.tone-bad {
      --sign-tone: var(--quader-status-bad);
    }
    .sign > p {
      margin: 0;
    }
    .what {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      font-weight: 600;
    }
    /* On the middle of the sentence's first line (R-UI-175). */
    .what > .material-icons {
      flex: none;
      margin-block: calc((var(--quader-line) - 1.125rem) / 2);
      color: var(--sign-tone);
      font-size: 1.125rem;
      font-weight: 400;
    }
    .sign > .often {
      color: var(--quader-text-muted);
    }
    .reserve {
      margin: 0;
      color: var(--quader-text-muted);
    }
    .sign > quader-disclosure {
      inline-size: 100%;
    }
    .audit {
      margin: var(--quader-space-2) 0 0;
    }
    .own,
    .acts {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    .own > quader-bastion-egress {
      min-inline-size: 0;
    }
    .acts {
      margin-block-start: var(--quader-space-4);
    }
  `,
})
export class BastionSigns {
  readonly bastion = input.required<Bastion>();
  /** An act of the card runs. */
  readonly busy = input(false);
  /** Why a declared registration's token is not rotated here, the card's sentence (R-UI-270). */
  readonly rotateReason = input('');
  /** The administrator has seen the sign; its `firstAt` goes back as the API gave it. */
  readonly acknowledge = output<BastionSign>();
  readonly disable = output<void>();
  readonly rotate = output<void>();
  /** The registration changed: the page reads the list again. */
  readonly changed = output<void>();

  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly heading = $localize`:@@bastion.signs.heading:Signs`;
  protected readonly help = $localize`:@@bastion.signs.help:What the main installation noticed about this Bastion. Nothing is switched off by itself.`;
  protected readonly addressMarks = ADDRESS_MARKS;
  protected readonly nameMarks = NAME_MARKS;

  protected readonly headingId = computed(() => `bastion-signs-${this.bastion().name}`);
  protected readonly canWrite = computed(() => this.session.has('endpoints:write'));
  /** The page of the Bastion's blocks is `limits:read`'s (R-UI-241). */
  protected readonly readsLimits = computed(() => this.session.has('limits:read'));
  protected readonly blocksLink = computed(() => ['/admin/bastions', this.bastion().name, 'limits', 'blocks']);
  protected readonly readsAudit = computed(() => this.session.has(AUDIT_CAPABILITY));
  /** The time the signs are judged at: the server's time of the read, never the browser's (Q-UI-1701). */
  protected readonly now = computed(() => judgedAt(this.bastion()));

  protected readonly blocks = computed(() => {
    const [b, now] = [this.bastion(), this.now()];
    const unlisted = signedAddress(b);
    return (b.signs ?? []).map((sign) => ({
      sign,
      tone: signTone(sign.kind),
      sentence: signSentence(sign),
      remedy: signRemedy(sign),
      count: formatCount(sign.count, this.locale),
      // Which of them count time windows is the API's: each of these says how long its own is. Every other counts calls.
      windows: sign.seen.windowSeconds !== undefined,
      // The bound of these two lies above the figure that is shown.
      reserve: sign.rule === 'over_limits' || sign.rule === 'over_throughput',
      // What passes through the Bastion is held off by its blocks; the sign of its own address adds that address.
      blocks: sign.kind === 'through',
      add: sign.rule === 'address' ? unlisted : null,
      since: sinceMoment(sign.firstAt, now),
      firstTitle: formatTime(sign.firstAt),
      seen: seenText(sign, now, this.locale),
      expected: expectedText(sign, this.locale),
      audit: { resourceType: 'bastion', resourceId: b.id, range: 'custom', from: rangeStart(sign.firstAt) },
    }));
  });
  /** The two acts help against what no healthy Bastion does; for the other kinds they would hit a Bastion that may do nothing wrong. */
  protected readonly offersActs = computed(() => this.canWrite() && this.blocks().some((b) => b.sign.kind === 'certain'));
}
