import { Component, LOCALE_ID, computed, inject, input } from '@angular/core';
import { Notifier } from '../../core/notifier';
import { SecurityKeyError } from '../../core/security-key';
import { faultText } from '../../core/http/failure';
import { FAILURE_WORDS, timeText } from '../../shared/failure-report';

/** A failure of the browser's security-key step, with the step it ended and when (R-AUTH-048, R-UI-216). */
export interface KeyFailure {
  readonly error: unknown;
  /** `sign-in`: the assertion of a sign-in; `register`: a key of the registration page. */
  readonly step: 'sign-in' | 'register';
  /** The relying party ID the step asked for: the challenge's at a sign-in, the page's host at a registration. */
  readonly rpId: string;
  readonly at: Date;
}

/** The name and the message of a thrown value: a `DOMException` is not an `Error` in every realm, so they are read as members. */
function member(error: unknown, key: 'name' | 'message'): string | null {
  const value = typeof error === 'object' && error !== null ? (error as Record<string, unknown>)[key] : undefined;
  return typeof value === 'string' && value !== '' ? value : null;
}

/** The name of a failure: a `DOMException`'s (`NotAllowedError`), or the reason of a `SecurityKeyError`. */
function nameOf(error: unknown): string {
  if (error instanceof SecurityKeyError) return error.reason;
  return member(error, 'name') ?? 'Error';
}

/**
 * What a person does about a failed security-key step, in their language. The browser's own words (the `DOMException`'s name and
 * message) stand below it, as an answer's facts stand under every failure (R-UI-216): a `NotAllowedError` alone says too little,
 * since the browser gives it for a cancel, a time-out and a key it does not know alike.
 */
export function keyFailureSentence(f: KeyFailure): string {
  const host = f.rpId;
  switch (nameOf(f.error)) {
    case 'NotAllowedError':
      return f.step === 'sign-in'
        ? $localize`:@@key-failure.not-allowed:The security-key step ended without a key: it was cancelled, it timed out, or the key is not declared for this installation. Sign in again and use a declared key.`
        : $localize`:@@key-failure.register-not-allowed:The registration ended without a key: it was cancelled or it timed out. Register again.`;
    case 'SecurityError':
      return f.step === 'sign-in'
        ? $localize`:@@key-failure.security:The browser refused the security-key step at this address. The declared keys answer only at ${host}:host: and the addresses below it: sign in there.`
        : $localize`:@@key-failure.register-security:The browser refused to register a key for ${host}:host:. A key needs this page at an https address, or at localhost.`;
    case 'InvalidStateError':
      return $localize`:@@key-failure.invalid-state:This key was registered on this page already. Use another key, or copy the entry above.`;
    case 'NotSupportedError':
    case 'algorithm':
      return $localize`:@@key-failure.not-supported:This key offers no key type Quader accepts: P-256 (ES256), Ed25519 (EdDSA) or RSA (RS256).`;
    case 'no-public-key':
      return $localize`:@@key-failure.no-public-key:The browser registered the key but does not hand out its public key. Register it in another browser.`;
    case 'unavailable':
      return $localize`:@@key-failure.unavailable:This browser offers no security keys or passkeys here. Use a current browser, at an https address.`;
    case 'AbortError':
      return $localize`:@@key-failure.abort:The security-key step was stopped. Try again.`;
    default:
      return $localize`:@@key-failure.other:The browser's security-key step failed. Try again; if it fails again, report it with the details below.`;
  }
}

/**
 * A failed security-key step (R-AUTH-048), shown as every failure is (R-UI-216): the sentence, then the browser's facts, the error's
 * name and its message as the browser wrote them, and the time; **Copy report** copies them. The step never reached the server, so there
 * is no status, call or request ID.
 */
@Component({
  selector: 'quader-key-failure',
  template: `
    <div class="notice" data-testid="key-failure">
      <span class="material-icons" aria-hidden="true">error</span>
      <div class="body">
        <p class="text" role="alert">{{ sentence() }}</p>
        <dl class="facts">
          <dt>{{ words.error }}</dt>
          <dd><code translate="no">{{ name() }}</code></dd>
          @if (browserText(); as m) {
            <dt>{{ words.browserText }}</dt>
            <dd lang="en" translate="no">{{ m }}</dd>
          }
          <dt>{{ words.time }}</dt>
          <dd><time [attr.datetime]="failure().at.toISOString()">{{ time() }}</time></dd>
        </dl>
        <div class="actions">
          <button class="btn btn-default" type="button" (click)="copyReport()">
            <span class="material-icons" aria-hidden="true">content_copy</span>
            <ng-container i18n="@@error.copy-report">Copy report</ng-container>
          </button>
        </div>
      </div>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    .notice {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-3);
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 1px solid var(--quader-error);
      border-radius: var(--quader-radius-m);
      background: var(--quader-error-container);
      color: var(--quader-on-error-container);
    }
    .notice > .material-icons {
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    .body {
      flex: 1 1 auto;
      min-inline-size: 0;
    }
    p {
      margin: 0;
    }
    .text {
      font-weight: 600;
    }
    .facts {
      margin-block-start: var(--quader-space-2);
    }
    code {
      overflow-wrap: anywhere;
    }
    .actions {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class KeyFailureNotice {
  readonly failure = input.required<KeyFailure>();

  private readonly locale = inject(LOCALE_ID);
  private readonly notifier = inject(Notifier);

  protected readonly words = {
    error: $localize`:@@key-failure.error:Browser error`,
    browserText: $localize`:@@key-failure.message:Browser's message`,
    time: FAILURE_WORDS.time,
  };
  protected readonly sentence = computed(() => keyFailureSentence(this.failure()));
  protected readonly name = computed(() => {
    const e = this.failure().error;
    return e instanceof SecurityKeyError ? `${e.name} (${e.reason})` : nameOf(e);
  });
  protected readonly browserText = computed(() => {
    const e = this.failure().error;
    return member(e, 'name') !== null ? member(e, 'message') : faultText(e);
  });
  protected readonly time = computed(() => timeText(this.failure().at, this.locale));

  protected async copyReport(): Promise<void> {
    const f = this.failure();
    const lines = [this.sentence(), '', `${this.words.error}: ${this.name()}`];
    const m = this.browserText();
    if (m) lines.push(`${this.words.browserText}: ${m}`);
    lines.push(`${this.words.time}: ${this.time()} (${f.at.toISOString()})`, `RP ID: ${f.rpId}`);
    try {
      await navigator.clipboard.writeText(lines.join('\n'));
      this.notifier.status($localize`:@@copy.done:Copied to the clipboard.`);
    } catch {
      this.notifier.alert($localize`:@@copy.failed:The clipboard is not available. Select the text and copy it.`);
    }
  }
}
