import { ChangeDetectionStrategy, Component, LOCALE_ID, afterNextRender, computed, inject, input, linkedSignal, output, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Bastion, BastionsApi } from '../../api/bastions-api';
import { LimitMode } from '../../api/limits-api';
import { ApiError } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Disclosure } from '../../shared/ui/disclosure';
import { Setting } from '../../shared/ui/setting';
import { formatCount } from '../limits/figures';
import { LimitModeDialog, ModeDialogData, ModeDraft, modeDraftSection } from '../limits/limit-mode';
import { UsageMeter } from '../usage/usage-meter';
import { stateOfRatio } from '../usage/usage-words';
import { BastionEgress } from './bastion-egress';
import { BastionLimitDetails } from './bastion-limit-details';
import { BastionPresetDialog, PresetDialogData } from './bastion-preset-dialog';
import { bastionState, blockedText, limitedText, meterText, overNumberLine, stateHelp, stateLines, stateParts } from './bastion-shared-state';
import { BastionStateLines } from './bastion-state-lines';
import { edgeBelowFigures, judgedAt, megabytesPerSecond } from './bastion-state';
import { PRESET_NAMES, PresetName, modeName, presetLabel } from './presets';
import { AgentMark, AgentMarks } from '../../shared/agent-fill';
import { FillField, UNITS, converted } from '../../shared/agent-fill-map';

const MB = 1e6;

/**
 * The section **Limits** of a Bastion's card (R-UI-240, Q-UI-1480): simple by default, details on demand.
 *
 * - **In plain view**: first the warnings an administrator has to see, one line each (Q-UI-1624: the edge figure below a request
 *   figure, Q-UI-1486; the addresses the Bastion connects from, Q-UI-1483), then four setting rows (Q-UI-1621), each with its help
 *   behind the info sign (R-UI-267): **Preset**, the design system's segmented control (Q-UI-1663), **Custom** a state of it shown and
 *   not offered, a change through the dialog that names what it replaces (Q-UI-1481); **Mode**, a segmented control of its two states
 *   whose other state opens the dialog of R-UI-182 for this Bastion, after recent authentication (R-LIM-044, Q-UI-1664); **Maximum
 *   throughput** in MB/s, 200 for a new registration, empty for unlimited (Q-BAS-455), the field, its unit and **Save** on one
 *   line and the meter's bar under the field (Q-UI-1662); **Now**, the replicas' state, live with the list (R-UI-213), the read rate only where no
 *   maximum is set, and the callers limited and the addresses blocked with a link to the Bastion's **Blocks**, all on one line of
 *   parts (W-41 D27), under it whose the state is, the replicas' together or each one's (Q-UI-85430), or "No report in the last 5 minutes".
 * - What the card puts after the rows (`[before-details]`: its section **Projects**, R-BAS-134).
 * - **Details**, closed, with its note: what the card puts first (`[details-start]`: the web interface's **Hide repositories**), the
 *   flood figures, the slots, the anonymous ceiling and the throughput by class (`<quader-bastion-limit-details>`), the addresses the Bastion connects from (R-UI-243), the link to the rules of the Bastion's
 *   place (R-UI-241), and what the card puts at its end (`[details-end]`: **Created**).
 *
 * Who changes what follows Q-BAS-325: `limits:write` the preset, the mode, the throughput and the figures; `endpoints:write` the
 * addresses; a reader sees each as its value in words (Q-UI-960). Every change reads the registration for its `ETag` and sends the merge
 * patch; a refusal stands under its control with every fact of its answer (R-UI-216), and the control keeps the server's value.
 */
@Component({
  selector: 'quader-bastion-limits',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, BastionEgress, BastionLimitDetails, BastionStateLines, Busy, Disclosure, ErrorNotice, RouterLink, Setting, UsageMeter],
  template: `
    <h3 [id]="headingId()" i18n="@@bastion.limits.heading">Limits</h3>

    <!-- The limits' warnings first, one line each (Q-UI-1624): the edge, then the addresses this Bastion connects from (R-UI-243). -->
    @if (edge(); as e) {
      <p class="hint warn line" data-testid="bastion-edge-warning">
        <span class="material-icons inline" aria-hidden="true">warning</span
        ><span i18n="@@bastion.limits.edge">{e, plural, =1 {The ingress refuses more than 1&nbsp;request a second per address, below this Bastion's flood figures.} other {The ingress refuses more than {{ edgeText(e) }}&nbsp;requests a second per address, below this Bastion's flood figures.}}</span>
      </p>
    }
    <quader-bastion-egress part="warnings" [bastion]="bastion()" (changed)="changed.emit()" />

    <!-- The preset (R-LIM-046): a holder of limits:write chooses one, a reader reads it. -->
    <quader-setting #presetRow label="Preset" i18n-label="@@bastion.preset.label" [help]="presetHelp" data-testid="bastion-preset-row">
      @if (canLimits()) {
        <!-- The design system's segmented control (Q-UI-1663), the chosen preset in the selected state. Custom is shown and not
             offered: no segment is chosen, and the neutral badge after the group says it, on the next line where the card has no room
             beside (a fourth segment wrapped the group at 1,024 px). -->
        <div class="preset-line">
          <div class="presets segmented" role="group" [attr.aria-labelledby]="presetRow.labelId">
            @for (p of presets; track p) {
              <button class="btn btn-default" type="button" [attr.aria-pressed]="preset() === p" (click)="choose(p)">{{ label(p) }}</button>
            }
          </div>
          @if (preset() === 'custom') {
            <span class="badge" data-testid="bastion-preset-custom" i18n="@@bastion.preset.custom">Custom</span>
          }
        </div>
      } @else {
        <span data-testid="bastion-preset-text">{{ label(preset()) }}</span>
      }
      @if (presetError(); as e) {
        <quader-error-notice below [error]="e" />
      }
    </quader-setting>

    <!-- The mode of this Bastion (R-LIM-044), beside the instance's: a segmented control of its two states (Q-UI-1664), the one in
         force selected; the other opens the dialog of R-UI-182 that switches it. A reader reads the word. -->
    <quader-setting #modeRow label="Mode" i18n-label="@@bastion.row.mode" [help]="modeHelp" data-testid="bastion-mode-row">
      @if (canLimits()) {
        <div class="modes segmented" role="group" [attr.aria-labelledby]="modeRow.labelId" data-testid="bastion-mode">
          @for (m of modes; track m) {
            <button class="btn btn-default" type="button" translate="no" [attr.aria-pressed]="mode() === m" (click)="chooseMode(m)">{{ modeName(m) }}</button>
          }
        </div>
      } @else {
        <span data-testid="bastion-mode-text" translate="no">{{ modeWord() }}</span>
      }
    </quader-setting>

    <!-- The maximum throughput (Q-BAS-455): a default is a value in the field, empty is unlimited; the meter under its field. -->
    <quader-setting
      label="Maximum throughput"
      i18n-label="@@bastion.row.throughput"
      [for]="canLimits() ? throughputId() : null"
      [help]="throughputHelp"
      data-testid="bastion-throughput-row"
    >
      @if (canLimits()) {
        <form data-agent-form="updateBastion" class="throughput-form" (submit)="saveThroughput($event)" novalidate>
          <input
            class="text-input field-w-number"
            type="text"
            inputmode="numeric"
            name="throughput"
            [id]="throughputId()"
            [value]="throughput()"
            [attr.aria-label]="throughputLabel()"
            [attr.aria-invalid]="throughputError() ? 'true' : null"
            [attr.aria-describedby]="throughputError() ? throughputId() + '-error' : null"
            (input)="throughput.set($any($event.target).value)"
          />
          <span class="unit" aria-hidden="true" i18n="@@bastion.throughput.unit">MB/s</span>
          <!-- "Save", the one word of a field's own save: with "Save changes" the line was wider than the control's column at 1,024 px in
               German, and the button stood under the field (Q-UI-1662). -->
          <button class="btn btn-confirm" type="submit" [disabled]="busy() || !throughputDirty()" [quaderBusy]="busy()" i18n="@@bastion.throughput.save-field">
            Save
          </button>
        </form>
        @if (throughputError(); as message) {
          <p class="field-error" [id]="throughputId() + '-error'">{{ message }}</p>
        }
        <quader-agent-mark [on]="marks()?.has('limits.throughput.bytesPerSecond') ?? false" />
      } @else {
        <span data-testid="bastion-throughput-text">{{ throughputText() }}</span>
      }
      @if (meterRatio() !== null) {
        <quader-usage-meter below class="meter" [ratio]="meterRatio()" [state]="meterState()" mode="enforce" [label]="meterLabel()" [text]="meterText()" />
      }
      @if (throughputFailure(); as e) {
        <quader-error-notice below [error]="e" />
      }
    </quader-setting>

    <!-- What the replicas reported in the last five minutes, live with the list (R-UI-213). -->
    <quader-setting label="Now" i18n-label="@@bastion.row.now" [help]="nowHelp()" data-testid="bastion-now">
      @if (state(); as s) {
        <!-- One line of parts (W-41 D27), each whole, the callers' link the last of them; a narrow card breaks between two parts. -->
        <p class="state-line">
          @for (p of parts(); track $index) {
            <span>{{ p }}</span>
          }
          @if (canReadRules()) {
            <span class="callers"
              ><a [routerLink]="blocksLink()" data-testid="bastion-state-callers"
                >@for (c of callers(); track $index; let last = $last) {<span>{{ c }}</span>@if (!last) {&ngsp;· }}</a
              ></span
            >
          } @else {
            <span class="callers" data-testid="bastion-state-callers"
              >@for (c of callers(); track $index; let last = $last) {<span>{{ c }}</span>@if (!last) {&ngsp;· }}</span
            >
          }
        </p>
        <!-- Whose the state is (Q-UI-85430), on every card: one sentence, a warning where a replica cannot use the Bastion's Valkey. -->
        <quader-bastion-state-lines [lines]="lines()" />
      } @else {
        <p class="muted state-line" data-testid="bastion-no-report" i18n="@@bastion.state.none">No report in the last 5&nbsp;minutes</p>
      }
    </quader-setting>

    <!-- The closed sections after the rows: what the card puts first (its section Projects, W-41's C2), then Details. -->
    <div class="sections">
      <ng-content select="[before-details]" />

      <quader-disclosure
        class="details"
        i18n-heading="@@bastion.details.heading"
        heading="Details"
        i18n-note="@@bastion.details.note"
        note="Web interface, flood protection, addresses, rules"
        [level]="3"
        [(expanded)]="detailsOpen"
      >
        <!-- What the card puts first into Details: the web interface's expert setting (R-BAS-131). -->
        <ng-content select="[details-start]" />
        <quader-bastion-limit-details [bastion]="bastion()" [canWrite]="canLimits()" [marks]="marks()" (changed)="changed.emit()" />
        <quader-bastion-egress part="list" [bastion]="bastion()" (changed)="changed.emit()" />
        @if (canReadRules()) {
          <p class="rules-link">
            <a [routerLink]="rulesLink()" i18n="@@bastion.limits.rules-link">Rules of this Bastion</a>
          </p>
        }
        <!-- What the card puts last into Details: its creation time (Q-UI-1620). -->
        <ng-content select="[details-end]" />
      </quader-disclosure>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    .state-line {
      display: flex;
      flex-wrap: wrap;
      column-gap: 0.25em;
      margin: 0;
    }
    /* The parts of the line, separated by a dot: it breaks between two parts, inside one only where that is longer than a line. */
    .state-line > span:not(:last-child)::after {
      content: ' · ';
    }
    .state-line > span {
      min-width: 0;
      overflow-wrap: anywhere;
    }
    /* The callers' link is two phrases: it breaks between them where the card has no room for both. */
    .state-line > .callers > span,
    .state-line > .callers > a > span {
      white-space: nowrap;
    }
    /* The meter under the field (Q-UI-1662): its bar as wide as the field, its figure where the unit stands after the field. */
    .meter {
      --quader-meter-bar: 0 0 var(--quader-field-width-number);
      --quader-meter-bar-max: none;
      --quader-meter-gap: var(--quader-space-3);
      --quader-meter-figure-wrap: normal;
    }
    .muted {
      color: var(--quader-text-muted);
    }
    /* A warning of the section spans the measure, one line at the wide width where its words allow. */
    .line {
      max-inline-size: var(--quader-settings-measure);
      margin-block: var(--quader-space-1);
    }
    .preset-line {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2);
    }
    .throughput-form {
      display: inline-flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-3);
    }
    .throughput-form .unit {
      margin-inline-end: var(--quader-space-2);
    }
    .field-error {
      margin: var(--quader-space-1) 0 0;
    }
    form {
      margin: 0;
    }
    .sections {
      margin-block-start: var(--quader-space-4);
    }
    .rules-link {
      margin-block: var(--quader-space-4) 0;
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-2);
    }
  `,
})
export class BastionLimits {
  readonly bastion = input.required<Bastion>();
  /** The marks of the fields the assistant set on the card (R-AGENT-014); the card holds them. */
  readonly marks = input<AgentMarks | null>(null);
  private readonly details = viewChild(BastionLimitDetails);
  /** The registration changed: the page reads the list again. */
  readonly changed = output<void>();

  private readonly api = inject(BastionsApi);
  private readonly drafts = inject(DraftStore);
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly presets = PRESET_NAMES;
  protected readonly label = presetLabel;
  /** The two states of the mode, in the order of its segmented control (Q-UI-1664). */
  protected readonly modes: readonly LimitMode[] = ['enforce', 'audit'];
  protected readonly modeName = modeName;

  protected readonly presetHelp = $localize`:@@bastion.help.preset:Internet: strict limits, administrators too. Partner network: the installation's own profiles. Internal: no limits, everything counted. A choice first shows what it replaces.`;
  protected readonly modeHelp = $localize`:@@bastion.help.mode:Enforce applies the download limits at this Bastion; Audit only counts them. Flood protection, ceiling, slots and throughput hold in both.`;
  protected readonly throughputHelp = $localize`:@@bastion.help.throughput:The Bastion's share of the link between the two networks: only what it does not hold crosses it. Several deployments divide it, the slots and the anonymous ceiling equally. Empty is unlimited.`;

  protected readonly canLimits = computed(() => this.session.has('limits:write'));
  protected readonly canReadRules = computed(() => this.session.has('limits:read'));
  protected readonly headingId = computed(() => `bastion-limits-${this.bastion().name}`);
  protected readonly throughputId = computed(() => `bastion-throughput-${this.bastion().name}`);
  /** The field's name holds its visible label (WCAG 2.5.3) and says whose throughput and the unit, which stands after it unheard. */
  protected readonly throughputLabel = computed(() => $localize`:@@bastion.throughput.label:Maximum throughput of ${this.bastion().name}:name: in MB/s`);
  protected readonly modeWord = computed(() => modeName(this.mode()));
  protected readonly rulesLink = computed(() => ['/admin/bastions', this.bastion().name, 'limits']);
  protected readonly blocksLink = computed(() => ['/admin/bastions', this.bastion().name, 'limits', 'blocks']);

  protected readonly detailsOpen = signal(false);
  protected readonly busy = signal(false);
  protected readonly presetError = signal<ApiError | null>(null);
  protected readonly throughputFailure = signal<ApiError | null>(null);
  private readonly throughputAttempted = signal(false);

  protected readonly preset = computed(() => this.bastion().limits.preset);
  protected readonly mode = computed(() => this.bastion().limits.mode);

  /** The time the state is judged at: the server's time of the read that answered the registration, never the browser's (Q-UI-1701). */
  private readonly now = computed(() => judgedAt(this.bastion()));
  protected readonly state = computed(() => bastionState(this.bastion(), this.now()));
  protected readonly parts = computed(() => {
    const s = this.state();
    // The read rate only where no maximum is set: with one, the meter under the field says it (F6 of W-39).
    return s ? stateParts(s, this.locale, this.cap() === null) : [];
  });
  /** Whose the limits, the blocks and the cache are, and what that means behind the row's sign (R-BAS-137, Q-UI-85430). */
  protected readonly lines = computed(() => {
    const over = this.overNumber();
    return [...stateLines(this.state()?.deployments ?? []), ...(over ? [{ text: over, warn: true }] : [])];
  });
  /** More replicas than the limits are divided by, as the main installation judged it. */
  private readonly overNumber = computed(() => overNumberLine(this.bastion(), this.locale));
  protected readonly nowHelp = computed(() => {
    const help = stateHelp(this.state());
    return this.overNumber()
      ? `${help} ${$localize`:@@bastion.over.help:More replicas run than its Helm chart names: set their number there instead of scaling by hand, or give the Bastion a Valkey of its own.`}`
      : help;
  });
  protected readonly edge = computed(() => edgeBelowFigures(this.bastion()));

  private readonly cap = computed(() => this.bastion().limits.throughput.bytesPerSecond);
  /** The rate closest to its share: a deployment's where its replicas share the state, else its busiest replica's (Q-UI-85430). */
  protected readonly meterRatio = computed(() => {
    const rate = this.state()?.rate;
    return rate?.shareBytesPerSecond ? rate.bytesPerSecond / rate.shareBytesPerSecond : null;
  });
  protected readonly meterState = computed(() => stateOfRatio(this.meterRatio(), 'enforce'));
  protected readonly meterLabel = computed(() => $localize`:@@bastion.state.meter:Throughput of ${this.bastion().name}:name: against its maximum`);
  protected readonly meterText = computed(() => {
    const s = this.state();
    return s ? meterText(s.rate, this.locale) : '';
  });
  protected readonly callers = computed(() => {
    const s = this.state();
    return s ? [limitedText(s.limited, this.locale), blockedText(s.blocked, this.locale)] : [];
  });

  /** The field's text: the server's figure in MB/s, empty for unlimited; set again whenever the server's figure changes. */
  private readonly serverThroughput = computed(() => {
    const v = this.cap();
    return v === null ? '' : String(Math.round((v / MB) * 1000) / 1000);
  });
  protected readonly throughput = linkedSignal(() => this.serverThroughput());
  protected readonly throughputDirty = computed(() => this.throughput().trim() !== this.serverThroughput());
  protected readonly throughputText = computed(() => {
    const v = this.cap();
    return v === null ? $localize`:@@limits.unlimited:Unlimited` : megabytesPerSecond(v, this.locale);
  });
  protected readonly throughputError = computed(() => {
    if (!this.throughputAttempted()) return null;
    const t = this.throughput().trim();
    return t === '' || (/^\d+$/.test(t) && Number(t) >= 1)
      ? null
      : $localize`:@@bastion.throughput.invalid:A whole number of MB/s from 1, or empty for unlimited.`;
  });

  constructor() {
    // After the sign-in the mode's switch asked for, its dialog opens again at this Bastion (R-UI-042); nothing is sent by itself.
    afterNextRender(() => {
      const draft = this.drafts.take<ModeDraft>(modeDraftSection(this.bastion().name));
      if (draft && this.canLimits()) void this.chooseMode(draft.to);
    });
  }

  /** The fields of the card's limits as the assistant's fill reaches them (R-AGENT-011): the maximum throughput in bytes a second, and
   *  the fields of Details. */
  agentFields(): ReadonlyMap<string, FillField> {
    const out = new Map<string, FillField>(this.details()?.agentFields() ?? []);
    if (!this.canLimits()) return out;
    // Whole MB/s as the field takes them, empty for unlimited; the API has no ceiling beyond int64, the largest a fill may give.
    out.set('limits.throughput.bytesPerSecond', converted(this.throughput, UNITS.megabytesPerSecond, MB, Number.MAX_SAFE_INTEGER, { none: '' }));
    return out;
  }

  protected edgeText(n: number): string {
    return formatCount(n, this.locale);
  }

  /** A preset applies after its dialog (Q-UI-1481); the pressed one changes nothing. */
  protected async choose(preset: PresetName): Promise<void> {
    if (preset === this.preset()) return;
    this.presetError.set(null);
    const ref = this.dialog.open<BastionPresetDialog, PresetDialogData, Versioned<Bastion>>(BastionPresetDialog, {
      data: { bastion: this.bastion(), preset },
      maxWidth: '40rem',
    });
    const result = await firstValueFrom(ref.closed);
    if (!result) return;
    this.notifier.status($localize`:@@bastion.preset.applied:The preset ${presetLabel(preset)}:preset: applies to ${this.bastion().name}:name:.`);
    this.changed.emit();
  }

  /** The mode's dialog of R-UI-182 for this Bastion, for the state not in force; the one in force changes nothing (Q-UI-1664). The
   * server asks for recent authentication (R-LIM-044). */
  protected async chooseMode(to: LimitMode): Promise<void> {
    if (to === this.mode()) return;
    const name = this.bastion().name;
    const send = async (mode: LimitMode): Promise<Versioned<Bastion>> => {
      const { etag } = await this.api.get(name);
      return this.api.configure(name, { limits: { mode } }, etag);
    };
    const ref = this.dialog.open<LimitModeDialog, ModeDialogData, unknown>(LimitModeDialog, {
      data: { to, bastion: { name, send } },
      maxWidth: '40rem',
    });
    const result = (await firstValueFrom(ref.closed)) as Versioned<Bastion> | undefined;
    if (!result) return;
    this.notifier.status($localize`:@@bastion.mode.switched:Mode of ${name}:name:: ${modeName(result.value.limits.mode)}:mode:.`);
    this.changed.emit();
  }

  protected async saveThroughput(event: Event): Promise<void> {
    event.preventDefault();
    this.throughputAttempted.set(true);
    if (this.throughputError() || this.busy()) return;
    const t = this.throughput().trim();
    const bytesPerSecond = t === '' ? null : Number(t) * MB;
    this.busy.set(true);
    this.throughputFailure.set(null);
    try {
      const name = this.bastion().name;
      const { etag } = await this.api.get(name);
      await this.api.configure(name, { limits: { throughput: { bytesPerSecond } } }, etag);
      this.throughputAttempted.set(false);
      this.marks()?.clear();
      this.notifier.status($localize`:@@bastion.throughput.saved:The maximum throughput of ${name}:name: is saved.`);
      this.changed.emit();
    } catch (e) {
      this.throughputFailure.set(asApiError(e));
      // The field keeps the server's value (R-UI-240); the refusal says what was sent.
      this.throughput.set(this.serverThroughput());
    } finally {
      this.busy.set(false);
    }
  }
}
