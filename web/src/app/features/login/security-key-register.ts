import { DOCUMENT } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { RegisteredKey, SecurityKeys } from '../../core/security-key';
import { Banner } from '../../shared/banner';
import { QuaderMark } from '../../shared/brand/quader-mark';
import { CodeWindow } from '../../shared/code/code-window';
import { TextField } from '../../shared/access/fields';
import { Busy } from '../../shared/ui/busy';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { KeyFailure, KeyFailureNotice } from './key-failure';

/** The name of a key in `auth.break_glass.security_keys` (R-AUTH-048): the configuration's own rule. */
const KEY_NAME = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const KEY_NAME_MAX = 64;

/** The entries of the keys registered on the page, as the Helm configuration takes them (R-AUTH-048). */
export function valuesSnippet(keys: readonly RegisteredKey[]): string {
  const entries = keys.map((k) => `        - name: ${k.name}\n          credential_id: ${k.credentialId}\n          public_key: ${k.publicKey}\n`);
  return `config:\n  auth:\n    break_glass:\n      security_keys:\n${entries.join('')}`;
}

/** The next free name `key-<n>` among the keys of the page. */
function nextName(keys: readonly RegisteredKey[]): string {
  const taken = new Set(keys.map((k) => k.name));
  let n = keys.length + 1;
  while (taken.has(`key-${n}`)) n++;
  return `key-${n}`;
}

/**
 * Registration of a security key or passkey of the local administrator (R-AUTH-048, `/login/security-key`): a screen without the
 * shell that needs no sign-in, since it is the way back when every key is lost and the identity provider is down. It registers a key
 * for the host it is opened at (the relying party ID), turns the key's credential ID and public key into an entry of
 * `config.auth.break_glass.security_keys`, and writes nothing to the server. Each further key is one more entry of the same snippet,
 * its name proposed as the next `key-<n>`, so a second key is the next step on the page (the owner's #25-D1).
 */
@Component({
  selector: 'quader-security-key-register',
  imports: [Banner, Busy, CodeWindow, Help, KeyFailureNotice, Loading, QuaderMark, RouterLink, TextField],
  template: `
    <quader-banner />
    <div class="bare-panel">
      <quader-mark class="bare-logo" [wordmark]="true" />
      <h1 tabindex="-1" i18n="@@security-key.heading">Register a security key</h1>
      <p i18n="@@security-key.intro">
        A security key or passkey for the local administrator. Nothing is sent to Quader: the page writes the entry for the Helm
        configuration.
      </p>
      <p class="host">
        <span class="help-anchor"><ng-container i18n="@@security-key.for">Registers keys for</ng-container>&ngsp;<code translate="no">{{ host }}</code></span
        ><quader-help [text]="hostHelp" [about]="hostAbout" />
      </p>

      <form data-agent-form="none" class="register" novalidate (submit)="register($event)">
        <quader-text-field
          width="name"
          name="key-name"
          i18n-label="@@security-key.name"
          label="Name"
          i18n-hint="@@security-key.name-hint"
          hint="Lower-case letters, digits and hyphens; one name per key."
          [(value)]="name"
          [error]="nameError()"
          [required]="true"
        />
        @if (waiting()) {
          <quader-loading i18n="@@security-key.waiting">Waiting for your key: touch it, or choose where the browser saves the passkey.</quader-loading>
        }
        @if (failure(); as f) {
          <quader-key-failure [failure]="f" />
        }
        <button class="btn btn-confirm" type="submit" [disabled]="waiting()" [quaderBusy]="waiting()">
          @if (keys().length === 0) {
            <ng-container i18n="@@security-key.register">Register a security key</ng-container>
          } @else {
            <ng-container i18n="@@security-key.register-another">Register another key</ng-container>
          }
        </button>
      </form>

      @if (keys().length > 0) {
        <section class="entries" aria-labelledby="security-key-entries">
          <h2 id="security-key-entries" i18n="@@security-key.entries">Entries for the Helm configuration</h2>
          <p role="status">
            @if (keys().length === 1) {
              <ng-container i18n="@@security-key.one">One key registered. Register a second one as a spare: any declared key signs in.</ng-container>
            } @else {
              <ng-container i18n="@@security-key.several">{{ keys().length }}&nbsp;keys registered.</ng-container>
            }
          </p>
          <p i18n="@@security-key.paste">
            Add the entries to <code translate="no">config.auth.break_glass.security_keys</code> beside the keys declared there, then roll
            out. The keys sign in after the rollout.
          </p>
          <quader-code-window [content]="snippet()" language="yaml" fileName="values.yaml" [copyLabel]="copyLabel" />
        </section>
      }

      <p class="back"><a routerLink="/" i18n="@@security-key.back">Back to Quader</a></p>
    </div>
  `,
  styles: `
    quader-banner:not(:empty) {
      display: block;
      margin-block-end: var(--quader-space-6);
    }
    p {
      margin: 0 0 var(--quader-space-4);
    }
    code {
      overflow-wrap: anywhere;
    }
    .register {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-3);
      margin-block-end: var(--quader-space-6);
    }
    .register quader-key-failure,
    .register quader-loading {
      align-self: stretch;
      margin-block: 0;
    }
    h2 {
      margin: 0 0 var(--quader-space-3);
      font: var(--quader-type-title-small);
    }
    .entries {
      margin-block-end: var(--quader-space-6);
    }
    .back {
      text-align: center;
    }
  `,
})
export class SecurityKeyRegister {
  private readonly security = inject(SecurityKeys);

  /** The relying party ID of every key registered here: the page's own host (Q-UI-1750). */
  protected readonly host = inject(DOCUMENT).location.hostname;
  protected readonly hostAbout = $localize`:@@security-key.for-about:the address a key answers to`;
  protected readonly hostHelp = $localize`:@@security-key.for-help:A key signs in at this host and the hosts below it only. Open this page at the address the local administrator signs in at, the host of config.server.base_url.`;
  protected readonly copyLabel = $localize`:@@security-key.copy:Copy entries`;

  protected readonly name = signal('key-1');
  protected readonly keys = signal<readonly RegisteredKey[]>([]);
  protected readonly waiting = signal(false);
  protected readonly failure = signal<KeyFailure | null>(null);
  protected readonly snippet = computed(() => valuesSnippet(this.keys()));

  protected readonly nameError = computed(() => {
    const n = this.name().trim();
    if (n === '') return $localize`:@@security-key.name-empty:Enter a name.`;
    if (n.length > KEY_NAME_MAX) return $localize`:@@security-key.name-long:At most 64\u00a0characters.`;
    if (!KEY_NAME.test(n)) return $localize`:@@security-key.name-pattern:Lower-case letters and digits, in words joined by single hyphens.`;
    if (this.keys().some((k) => k.name === n)) return $localize`:@@security-key.name-taken:A key of this name was registered above.`;
    return null;
  });

  protected async register(event: Event): Promise<void> {
    event.preventDefault();
    if (this.nameError() !== null) return;
    this.failure.set(null);
    this.waiting.set(true);
    try {
      const exclude = this.keys().map((k) => k.credentialId);
      const key = await this.security.register(this.name().trim(), this.host, exclude);
      this.keys.update((ks) => [...ks, key]);
      this.name.set(nextName(this.keys()));
    } catch (error) {
      this.failure.set({ error, step: 'register', rpId: this.host, at: new Date() });
    } finally {
      this.waiting.set(false);
    }
  }
}
