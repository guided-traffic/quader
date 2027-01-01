import { ValueList, aroundValue } from '../../shared/value-list';
import {
  Component,
  DestroyRef,
  Injector,
  LOCALE_ID,
  afterNextRender,
  computed,
  inject,
  input,
  model,
  output,
  resource,
  signal,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { formatTime } from '../../shared/time-format';
import { CopyButton } from '../../shared/copy-button';
import { RouterLink } from '@angular/router';
import { upstreamName } from '../../core/upstream-project';
import { oldReleasesText, presetTermsText, upstreamTokenWords } from './upstream/upstream-words';
import { ProviderTermsNote } from './upstream/provider-terms';
import { TermsConfirmation, TermsConfirmationLine } from './upstream/terms-confirmation';
import { ApiError, FieldProblem } from '../../api/problem';
import {
  FormatDescriptor,
  RegistryPresetChoice,
  RepositoriesApi,
  UpstreamPreset,
  UpstreamSignatures,
} from '../../api/repositories-api';
import { ConnectionTestOffer, ConnectionTestRun, NO_RUN, finishedRun } from '../../api/connection-test';
import { ConnectionTest } from '../../shared/ui/connection-test';
import { acceptExpiredHint, acceptExpiredReleasesHint } from '../../shared/field-words';
import { factLabel } from '../../shared/ui/connection-test-words';
import { ErrorNotice } from '../../shared/error-notice';
import { heldWhileFocused } from '../../shared/held-while-focused';
import { Disclosure } from '../../shared/ui/disclosure';
import { fieldMessage, problemsAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { RepositoryForm } from './repository-model';
import {
  UpstreamAuthMode,
  UpstreamForm,
  UpstreamHeader,
  UpstreamHost,
  UpstreamSources,
  addressDiffers,
  credentialHosts,
  effectiveUrl,
  normalizedUrl,
  passwordAskedAgain,
  presetPace,
  probePathOf,
  shownHosts,
  triedWords,
  upstreamDefaultsOf,
  upstreamTestBody,
  withoutPackageNames,
} from './upstream-model';
import { SessionStore } from '../../core/session-store';
import { controlIdOf, numberOrText, valueAt } from './settings-schema';
import { Busy } from '../../shared/ui/busy';
import { ClientCertificatesApi } from '../../api/client-certificates-api';
import { certificateChoices, upstreamHost } from './certificate-choice';
import { OutboundProxiesApi } from '../../api/outbound-proxies-api';
import { valueOf } from '../../shared/paged-resource';
import { SourceAccess, SourceHostChoice, SourceHosts, withSourceHosts } from './upstream/source-access';

/** The directories of an Alpine remote's tree, which only a holder of `repositories:write-config` names (formats/alpine.md Q-APK-108070). */
const APK_DIRECTORIES = '/apk/directories';

/**
 * The setting a failed stage asks for, by its reason (R-UI-288): an RPM upstream that signs its metadata while the form holds no
 * upstream keys (formats/rpm.md Q-RPM-94); a Hex upstream other than hex.pm while the form holds no key, whose public key the advanced
 * settings keep (formats/hex.md R-HEX-023, Q-HEX-123); a Debian release past its Valid-Until (formats/debian.md Q-DEB-23062); an Alpine
 * tree whose indexes stand in other directories than the test asked for (formats/alpine.md Q-APK-108080). Upstream keys that have expired are the format's own setting (`settingAsked`).
 */
const SETTING_OF_REASON: Readonly<Record<string, string>> = {
  rpm_upstream_keys_missing: '/rpm/upstreamKeys',
  hex_key_missing: '/hex/upstreamPublicKey',
  vsx_upstream_key_untrusted: '/vsx/upstreamKeys',
  valid_until_passed: '/deb/acceptExpiredReleases',
  apk_directory_missing: APK_DIRECTORIES,
};

/** The setting a failed stage of a test of the format leads to, undefined for a reason that asks for none. */
function settingAsked(reason: string, format: string): string | undefined {
  // The keys of an RPM or a Debian upstream that have expired (formats/rpm.md Q-RPM-1873).
  return reason === KEYS_EXPIRED ? `/${format}/upstreamKeys` : SETTING_OF_REASON[reason];
}

const KEYS_EXPIRED = 'upstream_keys_expired';
const RELEASE_EXPIRED = 'valid_until_passed';

/** The id of the section; a server error at a pointer of the upstream settings that has no control lands here. */
export const UPSTREAM_SECTION_ID = 'f-remote-upstream';

const MEMBER_POINTERS = [
  '/remote/url',
  '/remote/authMode',
  '/remote/username',
  '/remote/password',
  '/remote/extraHosts',
  '/remote/cache/metadataTtlSeconds',
  '/remote/cache/notFoundTtlSeconds',
  '/remote/cache/unusedRetentionHours',
  '/remote/limits/maxArtifactBytes',
  '/remote/limits/maxUpstreamRequestsPerMinute',
  '/remote/availability/mode',
  '/remote/downloadOnProbe',
  '/remote/privateAddresses',
  '/remote/outboundProxy',
  '/remote/clientCertificate',
  '/remote/headers',
  '/remote/sources',
];

/** The pointers whose controls sit in the region Upstream details: an error at one of them opens it (R-UI-083). */
const DETAIL_POINTERS = [
  '/remote/extraHosts',
  '/remote/cache',
  '/remote/limits',
  '/remote/availability',
  '/remote/downloadOnProbe',
  '/remote/privateAddresses',
  '/remote/outboundProxy',
  '/remote/clientCertificate',
  '/remote/headers',
  '/remote/sources',
];

/**
 * The control a field error of the upstream settings belongs to (`/remote/url`, `/remote/password/value`), the row for an entry of a list,
 * or null for a pointer that is not theirs (the mode and the mirror members are the Mirror section's).
 */
export function upstreamTarget(pointer: string): string | null {
  if (pointer === '/remote' || pointer.startsWith('/remote/mirror') || pointer === '/remote/mode') {
    return null;
  }
  if (!pointer.startsWith('/remote/')) return null;
  const row = /^\/remote\/(?:extraHosts|headers)\/\d+(?=\/|$)/.exec(pointer);
  if (row) return `${controlIdOf(row[0])}-row`;
  const known = MEMBER_POINTERS.find((m) => pointer === m || pointer.startsWith(`${m}/`));
  return known ? controlIdOf(known) : UPSTREAM_SECTION_ID;
}

/** The label a summary shows for a field error of the upstream settings, or null. */
export function upstreamPointerLabel(pointer: string): string | null {
  if (upstreamTarget(pointer) === null) return null;
  if (pointer.startsWith('/remote/url')) return $localize`:@@upstream.url:Upstream URL`;
  if (pointer.startsWith('/remote/authMode')) return $localize`:@@upstream.auth:Authentication`;
  if (pointer.startsWith('/remote/username')) return $localize`:@@upstream.username:Username`;
  if (pointer.startsWith('/remote/password')) return $localize`:@@upstream.password:Password or token`;
  if (pointer.startsWith('/remote/extraHosts')) return $localize`:@@upstream.hosts:Further hosts`;
  if (pointer.startsWith('/remote/cache/metadataTtlSeconds')) {
    return $localize`:@@upstream.metadata-ttl:Metadata cache period in seconds`;
  }
  if (pointer.startsWith('/remote/cache/notFoundTtlSeconds')) {
    return $localize`:@@upstream.notfound-ttl:Negative cache period in seconds`;
  }
  if (pointer.startsWith('/remote/cache/unusedRetentionHours')) {
    return $localize`:@@upstream.unused:Remove cached content no client used`;
  }
  if (pointer.startsWith('/remote/limits/maxArtifactBytes')) return $localize`:@@upstream.max-artifact:Largest file in bytes`;
  if (pointer.startsWith('/remote/limits/maxUpstreamRequestsPerMinute')) {
    return $localize`:@@upstream.pace:Requests to the upstream per minute, at most`;
  }
  if (pointer.startsWith('/remote/availability')) return $localize`:@@upstream.offline:Offline`;
  if (pointer.startsWith('/remote/downloadOnProbe')) {
    return $localize`:@@upstream.download-on-probe:Start the download when a version is asked for`;
  }
  if (pointer.startsWith('/remote/privateAddresses')) return $localize`:@@upstream.private-addresses:Reach private addresses`;
  if (pointer.startsWith('/remote/outboundProxy')) return $localize`:@@upstream.proxy:Outbound proxy`;
  if (pointer.startsWith('/remote/clientCertificate')) return $localize`:@@upstream.client-certificate:Client certificate`;
  if (pointer.startsWith('/remote/headers')) return $localize`:@@upstream.headers:Custom headers`;
  if (pointer.startsWith('/remote/sources')) return $localize`:@@upstream.sources:Access to module sources`;
  return $localize`:@@upstream.heading:Upstream`;
}

/** What the select **Outbound proxy** shows for a value of `remote.outboundProxy` (R-REPO-037). */
export function upstreamProxyLabel(v: { readonly mode?: string; readonly name?: string | null } | null | undefined): string {
  switch (v?.mode) {
    case 'direct':
      return $localize`:@@upstream.proxy.direct:No proxy`;
    case 'named':
      return v.name ?? '';
    default:
      return $localize`:@@upstream.proxy.default:Installation default`;
  }
}

/** What the select **Authentication** shows for a value of `remote.authMode`. */
export function upstreamAuthLabel(mode: string): string {
  switch (mode) {
    case 'basic':
      return $localize`:@@upstream.auth.basic:Username and password`;
    case 'bearer':
      return $localize`:@@upstream.auth.bearer:Bearer token`;
    default:
      return $localize`:@@upstream.auth.none:None`;
  }
}

/** A row taken out of a list of the section: the list's pointer and the row's place in it. */
export interface RemovedRow {
  readonly list: '/remote/extraHosts' | '/remote/headers';
  readonly index: number;
}

/**
 * The upstream of a remote repository (R-UI-082, R-UI-084, R-UI-085, R-REPO-024, R-REPO-033, R-REPO-062, R-REPO-064): a button per
 * well-known registry of the format, the URL starting with the default one, the credentials (the password is write-only: sent
 * when typed, never read back into the field) with the hosts that receive them named under it, **Test connection** right there,
 * and the closed region **Upstream details** with the further hosts, the cache periods as values, the outbound proxy and, on the settings page,
 * Offline. The test shows its stages as they are decided (R-UI-288); one that finds the registry's token service on a host the
 * repository may not reach offers to allow that host.
 * What the section writes is `upstreamOf` of upstream-model.ts: on a create only what differs from the defaults (Q-UI-80).
 */
@Component({
  selector: 'quader-upstream-settings',
  imports: [Busy, ConnectionTest, CopyButton, Disclosure, ErrorNotice, NgTemplateOutlet, ProviderTermsNote, RouterLink, SourceAccess, SourceHosts, TermsConfirmationLine, ValueList],
  template: `
    <section class="upstream" [id]="sectionId" tabindex="-1" aria-labelledby="upstream-heading">
      <h2 id="upstream-heading" i18n="@@upstream.heading">Upstream</h2>
      @if (byPath()) {
        <p class="hint" i18n="@@upstream.intro.files">The server this repository fetches files from.</p>
      } @else {
        <p class="hint" i18n="@@upstream.intro.registry">The registry this repository fetches from.</p>
      }

      <div class="upstream-grid">
        @if (presets().length > 0) {
          <div class="field" role="group" aria-labelledby="upstream-presets-label">
            <!-- The mark of the terms of the pressed registry's provider (R-REPO-062, Q-UI-2322): its note on hover, its link to the
                 terms; the save asks to confirm them. On the label's line, because after a pressed button that ends its line it takes a
                 line of its own or pushes the buttons into one more (Anaconda main at 390 px). -->
            <span class="presets-head">
              <span id="upstream-presets-label" class="field-label" i18n="@@upstream.presets">Well-known registries</span>
              @if (providerTerms(); as terms) {
                <quader-provider-terms [terms]="terms" />
              }
            </span>
            <div class="presets">
              @for (p of presets(); track p.id) {
                <button
                  class="btn btn-default preset"
                  type="button"
                  translate="no"
                  [attr.aria-pressed]="pressed(p)"
                  (click)="choose(p)"
                >
                  {{ p.displayName }}
                </button>
              }
            </div>
            <!-- The registry is offered to every project already (R-UI-191, Q-UI-836): one line, and nothing stops the create. -->
            @if (termsOf(); as terms) {
              <p class="hint" data-testid="upstream-terms">{{ terms }}</p>
            }
            @if (endedOf(); as ended) {
              <p class="hint" data-testid="upstream-ended">{{ ended }}</p>
            }
            @if (centralOf(); as c) {
              <p class="hint central" data-testid="upstream-central">
                <ng-container i18n="@@wellknown.central">{{ c.displayName }} is offered to every project as <span class="with-stop"><code translate="no">{{ c.name }}</code>.</span> A virtual repository can list it instead of a remote of your own.</ng-container>&ngsp;<a [routerLink]="virtualLink()" [queryParams]="virtualQuery()" i18n="@@wellknown.central.link">New virtual repository</a>
              </p>
            }
          </div>
        }

        <!-- The installation's own registries, after the public ones (R-UI-082, R-REPO-076, Q-UI-907): a button sets the URL, the
             further hosts follow it until they are edited, and no button sets a credential. -->
        @if (own().length > 0) {
          <div class="field" role="group" aria-labelledby="upstream-own-label">
            <span id="upstream-own-label" class="field-label" i18n="@@upstream.own-presets">Registries of this installation</span>
            <div class="presets">
              @for (p of own(); track p.url) {
                <button
                  class="btn btn-default preset"
                  type="button"
                  translate="no"
                  [attr.aria-pressed]="pressed(p)"
                  (click)="choose(p)"
                >
                  {{ p.displayName }}
                </button>
              }
            </div>
          </div>
        }

        <div class="field">
          <label class="field-label" for="f-remote-url" i18n="@@upstream.url">Upstream URL</label>
          <input
            id="f-remote-url"
            class="text-input field-w-full"
            type="text"
            inputmode="url"
            autocomplete="off"
            spellcheck="false"
            [value]="upstream().url"
            [attr.aria-invalid]="urlError() ? 'true' : invalid('/remote/url')"
            aria-describedby="d-remote-url"
            (input)="set({ url: $any($event.target).value })"
            (blur)="leaveUrl()"
          />
          <!-- The hint names the buttons the form offers above the field: the public ones, the installation's, or both (R-UI-082). -->
          <p id="d-remote-url" class="hint">
            @if (presets().length > 0 && own().length > 0) {
              <ng-container i18n="@@upstream.url.hint-both">Choose a well-known registry or one of this installation, or enter the address of another.</ng-container>
            } @else if (presets().length > 0) {
              <ng-container i18n="@@upstream.url.hint-presets">Choose a well-known registry or enter the address of another.</ng-container>
            } @else if (own().length > 0) {
              <ng-container i18n="@@upstream.url.hint-own">Choose a registry of this installation or enter the address of another.</ng-container>
            } @else {
              <ng-container i18n="@@upstream.url.hint-required"
                >This format has no well-known upstream: enter the address of the registry.</ng-container
              >
            }
          </p>
          @if (urlError()) {
            <p class="field-error" i18n="@@upstream.url.required">Enter the address of the registry, such as https://registry.example.com/.</p>
          }
          @for (e of problems('/remote/url'); track $index) {
            <p class="field-error">{{ message(e) }}</p>
          }
        </div>

        <!-- A format whose upstream takes a token alone offers that token as one optional field, under the upstream's name for it
             (formats/huggingface.md R-HF-014): typing it chooses bearer authentication, an empty field none. -->
        @if (!token()) {
          <div class="field">
            <label class="field-label" for="f-remote-authMode" i18n="@@upstream.auth">Authentication</label>
            <select
              id="f-remote-authMode"
              class="select-input field-w-name"
              [attr.aria-invalid]="invalid('/remote/authMode')"
              (change)="set({ authMode: $any($event.target).value })"
            >
              @for (m of authModes; track m) {
                <option [value]="m" [selected]="upstream().authMode === m">{{ authLabel(m) }}</option>
              }
            </select>
            @for (e of problems('/remote/authMode'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>
        }

        @if (upstream().authMode === 'basic' && !token()) {
          <div class="field">
            <label class="field-label" for="f-remote-username" i18n="@@upstream.username">Username</label>
            <input
              id="f-remote-username"
              class="text-input field-w-name"
              type="text"
              autocomplete="off"
              spellcheck="false"
              [value]="upstream().username"
              [attr.aria-invalid]="invalid('/remote/username')"
              (input)="set({ username: $any($event.target).value })"
            />
            @for (e of problems('/remote/username'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>
        }

        @if (upstream().authMode !== 'none' || token()) {
          <div class="field">
            @if (token(); as t) {
              <label class="field-label" for="f-remote-password">{{ t.label }}</label>
            } @else {
              <label class="field-label" for="f-remote-password" i18n="@@upstream.password">Password or token</label>
            }
            <input
              id="f-remote-password"
              class="text-input field-w-name"
              type="password"
              autocomplete="new-password"
              spellcheck="false"
              [value]="upstream().password"
              [attr.aria-invalid]="invalid('/remote/password')"
              aria-describedby="d-remote-password d-remote-credential-hosts"
              (input)="setPassword($any($event.target).value)"
            />
            <p id="d-remote-password" class="hint">
              @switch (upstream().passwordStored) {
                @case ('sealed') {
                  @if (askedAgain()) {
                    <ng-container i18n="@@upstream.password.address-changed"
                      >The address differs from the stored one, so the stored password is not kept for it: type it again to save, or remove
                      it.</ng-container
                    >
                  } @else {
                    <ng-container i18n="@@upstream.password.stored"
                      >A password is stored and is not shown. Leave the field empty to keep it; type one to replace it.</ng-container
                    >
                  }
                }
                @case ('reference') {
                  <ng-container i18n="@@upstream.password.reference"
                    >A reference to a secret file or variable is stored. Leave the field empty to keep it; type a password to replace it.</ng-container
                  >
                }
                @default {
                  @if (token(); as t) {
                    {{ t.hint }}
                  } @else {
                    <ng-container i18n="@@upstream.password.hint"
                      >Sealed when you save, then never shown again. With bearer authentication this is the token.</ng-container
                    >
                  }
                }
              }
            </p>
            @if (upstream().authMode === 'none') {
              <p id="d-remote-credential-hosts" class="hint credential-hosts"></p>
            } @else if (credentialLine(); as line) {
              <p id="d-remote-credential-hosts" class="hint credential-hosts">{{ line.before }}<quader-value-list [values]="line.hosts" [stop]="line.stop" />{{ line.after }}</p>
            } @else {
              <p id="d-remote-credential-hosts" class="hint credential-hosts"></p>
            }
            @if (upstream().passwordStored !== 'none') {
              <label class="check-row" for="f-remote-clearPassword">
                <input
                  id="f-remote-clearPassword"
                  type="checkbox"
                  [checked]="upstream().clearPassword"
                  (change)="clearPassword($any($event.target).checked)"
                />
                <span i18n="@@upstream.password.clear">Remove the stored password</span>
              </label>
            }
            @for (e of problems('/remote/password'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>
        }
      </div>

      @if (uncheckedNotice(); as u) {
        <!-- A saved remote whose upstream signs while no key checks it (Q-UI-2379): the same two ways as the failed stage, the test that
             offers the upstream's key and the field. -->
        <div class="banner-warning unchecked-signature" role="status" data-testid="upstream-unchecked-signature">
          <span class="material-icons inline warn" aria-hidden="true">warning</span>
          <div class="unchecked-body">
            <p i18n="@@upstream.unchecked.text">The upstream signs its metadata, but no key is entered to check them.</p>
            <div class="asked-actions">
              <button class="btn btn-default" type="button" data-testid="upstream-unchecked-test" [disabled]="testing()" [quaderBusy]="testing()" (click)="test()" i18n="@@upstream.unchecked.test">Test the connection</button>
              @if (formatFields()) {
                <button class="btn btn-tertiary" type="button" data-testid="upstream-unchecked-open" (click)="openSetting(u.setting)" i18n="@@upstream.test.enter-keys">Enter the keys yourself</button>
              }
            </div>
          </div>
        </div>
      }
      <div class="test">
        <!-- While the notice stands, its Test the connection is the test's one button: the result then takes the notice's place. -->
        @if (!uncheckedNotice()) {
          <button class="btn btn-default" type="button" [disabled]="testing()" [quaderBusy]="testing()" (click)="test()">
            <ng-container i18n="@@upstream.test">Test connection</ng-container>
          </button>
        }
        @if (upstream().passwordStored !== 'none' && upstream().password === '') {
          <span class="hint" i18n="@@upstream.test.stored"
            >The test does not use the stored password; type it to test with it.</span
          >
        }
      </div>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" />
      }
      @if (testing() || testRun().stages.length > 0) {
        <quader-connection-test class="test-result" [run]="testRun()" [running]="testing()" [at]="testedAt()">
          @if (foreignTokenHost(); as host) {
            <div class="allow">
              <p i18n="@@upstream.test.allow-hint">Allow the host as a further host if it is the registry's own token service.</p>
              <button class="btn btn-default" type="button" data-testid="upstream-allow-host" (click)="allow(host)">
                <ng-container i18n="@@upstream.test.allow">Allow</ng-container>&ngsp;<span translate="no">{{ host }}</span>
              </button>
            </div>
          }
          @if (tryFile() && testRun().result?.passed === false) {
            <ng-container [ngTemplateOutlet]="fileTry" />
          }
          @if (askedSetting() && testRun().result?.passed === false) {
            <ng-container [ngTemplateOutlet]="settingAsk" />
          }
        </quader-connection-test>
        @if (askedSetting() && testRun().result?.passed === true) {
          <ng-container [ngTemplateOutlet]="settingAsk" />
        }
        @if (tryFile() && testRun().result?.passed === true) {
          <ng-container [ngTemplateOutlet]="fileTry" />
        }
      }
      <!-- The setting the failed stage asks for (Q-UI-2378): the key the upstream publishes, offered with what to compare (Q-RPM-95), or
           the keys Quader ships (Q-RPM-100, Q-DEB-76170), and the way to the field in the advanced settings. Under the failed stage, or
           under a passed test that offers keys. Only where the place shows the format's fields. -->
      <ng-template #settingAsk>
        @if (askedSetting(); as asked) {
          <div class="asked-setting" data-testid="upstream-asked-setting">
            @if (asked.setting === apkDirectories) {
              <!-- The directories found where the remote names none (Q-APK-108080); a failed stage's reason says what to do already. -->
              @if (asked.offer; as offer) {
                <p i18n="@@upstream.test.directories-hint">This remote names no directory, and the default ones are not there. Until directories are named, a first upload is compared only with its own directory and the lists this remote stored.</p>
                <dl class="offer-facts" data-testid="upstream-directories-offer">
                  <dt i18n="@@upstream.test.directories-found">Found below the address</dt>
                  @for (d of offer.values ?? []; track d) {
                    <dd translate="no">{{ d }}</dd>
                  }
                </dl>
                @if (storesNamedOnly()) {
                  <p data-testid="upstream-directories-mirror" i18n="@@upstream.test.directories-mirror">The packages your include patterns name are then stored from these directories. No whole directory is copied.</p>
                }
              }
            } @else if (asked.offer; as offer) {
              <!-- A key Quader ships with a preset is no trust on first use (Q-RPM-100): the form says where it comes from, not the
                   sentence to compare the fingerprint, which stands for a key of the upstream's own file (Q-RPM-95). -->
              @if (shippedWith(offer); as preset) {
                @if (severalKeys(offer)) {
                  <p data-testid="upstream-key-shipped" i18n="@@upstream.test.keys-shipped-hint">Quader ships the keys of the well-known registry <span translate="no">{{ preset }}</span>. This one verifies what the test has read:</p>
                } @else {
                  <p data-testid="upstream-key-shipped" i18n="@@upstream.test.key-shipped-hint">Quader ships this key for the well-known registry <span translate="no">{{ preset }}</span>.</p>
                }
              } @else {
                <p i18n="@@upstream.test.key-offer-hint">The upstream publishes the key that signs it. Compare the fingerprint with the one the upstream's vendor publishes before you use the key.</p>
              }
              <!-- The key's facts are its details: it is named by its user ID, the fingerprint stands here to compare, with a copy action (R-UI-283). -->
              <dl class="offer-facts" data-testid="upstream-key-offer" data-detail>
                @for (f of offerFacts(offer); track f.name) {
                  <dt>{{ f.label }}</dt>
                  @if (f.name === 'fingerprint') {
                    <dd class="fingerprint">
                      <code translate="no">{{ f.value }}</code>
                      <quader-copy-button class="on-line" [value]="f.value" i18n-label="@@upstream.test.copy-fingerprint" label="Copy the fingerprint" [quiet]="true" />
                    </dd>
                  } @else {
                    <dd translate="no">{{ f.value }}</dd>
                  }
                }
              </dl>
            } @else if (asked.reason === releaseExpired) {
              <p data-testid="upstream-accept-expired-release">{{ acceptExpiredReleasesHint() }}</p>
            } @else if (asked.reason === keysExpired) {
              <!-- The reason of an expired key says what to paste already; here is the way for an archive (Q-RPM-14500). -->
              <p data-testid="upstream-accept-expired">{{ acceptExpiredHint() }}</p>
            } @else {
              <p i18n="@@upstream.test.keys-field-hint">Paste the upstream's keys in the advanced settings, so that Quader checks what it signs.</p>
            }
            @if (asked.setting !== apkDirectories || !writeRestricted()) {
              <div class="asked-actions">
                @if (asked.offer; as offer) {
                  <button class="btn btn-default" type="button" data-testid="upstream-use-offer" (click)="useOffer(offer)">
                    @if (asked.setting === apkDirectories) {
                      <ng-container i18n="@@upstream.test.use-directories">Use these directories</ng-container>
                    } @else if (severalKeys(offer)) {
                      <ng-container i18n="@@upstream.test.use-keys">Use these keys</ng-container>
                    } @else {
                      <ng-container i18n="@@upstream.test.use-key">Use this key</ng-container>
                    }
                  </button>
                }
                <button
                  class="btn"
                  [class.btn-default]="asked.offer === null"
                  [class.btn-tertiary]="asked.offer !== null"
                  type="button"
                  data-testid="upstream-open-setting"
                  (click)="openSetting(asked.setting)"
                >
                  @if (asked.reason === releaseExpired) {
                    <ng-container i18n="@@upstream.test.show-setting">Show the setting</ng-container>
                  } @else if (asked.setting === apkDirectories) {
                    <ng-container i18n="@@upstream.test.enter-directories">Name the directories yourself</ng-container>
                  } @else {
                    <ng-container i18n="@@upstream.test.enter-keys">Enter the keys yourself</ng-container>
                  }
                </button>
              </div>
            }
          </div>
        }
      </ng-template>
      <!-- A file server that refuses its folder (Q-UI-2009): the test asks a file below the URL in its place (Q-REPO-546); the top of a
           tree of an RPM repository is tested at a folder of the tree (Q-RPM-27630), a Debian archive at a suite, also where the archive
           answered and nothing signed was asked (Q-DEB-76160). Enter runs the test, never the page's save. Under the failed stage, or
           under a passed test, so another can be tried. -->
      <ng-template #fileTry>
        <div class="try-file" data-testid="upstream-try-file">
          @if (folderRefused() || nothingSigned()) {
            <p>{{ tried().hint }}</p>
          }
          <label class="field-label" for="f-remote-test-path">{{ tried().label }}</label>
          <div class="field-action-row">
            <input
              id="f-remote-test-path"
              class="text-input"
              [class]="tried().width"
              type="text"
              autocomplete="off"
              spellcheck="false"
              translate="no"
              [attr.placeholder]="tried().example"
              [value]="filePath()"
              (input)="filePath.set($any($event.target).value)"
              (keydown.enter)="$event.preventDefault(); testFile()"
            />
            <button
              class="btn btn-default"
              type="button"
              [disabled]="testing() || filePath().trim() === ''"
              [quaderBusy]="testing()"
              (click)="testFile()"
            >{{ tried().action }}</button>
          </div>
        </div>
      </ng-template>

      <quader-disclosure
        class="upstream-details"
        [inline]="true"
        i18n-heading="@@upstream.details"
        heading="Upstream details"
        [expanded]="detailsOpen()"
        (expandedChange)="detailsOpened.set($event)"
      >
        <div class="upstream-grid details">
          @if (termsConfirmation(); as confirmed) {
            <quader-terms-confirmation [confirmation]="confirmed" [formats]="formats()" />
          }
          <div class="field" role="group" aria-labelledby="upstream-hosts-label" [id]="hostsId">
            <span id="upstream-hosts-label" class="field-label" i18n="@@upstream.hosts">Further hosts</span>
            <p class="hint" i18n="@@upstream.hosts.hint">
              Hosts the upstream's documents and its token service may lead to. Only a host that receives the credential gets it.
            </p>
            @for (h of hosts(); track $index; let i = $index) {
              <div class="host-row" [id]="'f-remote-extraHosts-' + i + '-row'">
                <label class="visually-hidden" [for]="'f-remote-extraHosts-' + i" i18n="@@upstream.hosts.pattern">Host pattern</label>
                <input
                  class="text-input field-w-name"
                  type="text"
                  autocomplete="off"
                  spellcheck="false"
                  translate="no"
                  [id]="'f-remote-extraHosts-' + i"
                  [value]="h.pattern"
                  [attr.aria-invalid]="invalid('/remote/extraHosts/' + i)"
                  (input)="setHost(i, { pattern: $any($event.target).value })"
                />
                <label class="check-row" [for]="'f-remote-extraHosts-' + i + '-send'">
                  <input
                    type="checkbox"
                    [id]="'f-remote-extraHosts-' + i + '-send'"
                    [checked]="h.sendCredentials"
                    (change)="setHost(i, { sendCredentials: $any($event.target).checked })"
                  />
                  <span i18n="@@upstream.hosts.send">Receives the credential</span>
                </label>
                <button class="btn btn-tertiary" type="button" (click)="removeHost(i)">
                  <ng-container i18n="@@upstream.hosts.remove">Remove</ng-container><span class="visually-hidden">&ngsp;{{ h.pattern }}</span>
                </button>
              </div>
              @for (e of problems('/remote/extraHosts/' + i); track $index) {
                <p class="field-error">{{ message(e) }}</p>
              }
            } @empty {
              <p class="hint" i18n="@@upstream.hosts.none">No further host.</p>
            }
            <div>
              <button class="btn btn-default" type="button" (click)="addHost()">
                <ng-container i18n="@@upstream.hosts.add">Add host</ng-container>
              </button>
            </div>
            @if (listProblem('/remote/extraHosts'); as e) {
              <p class="field-error">{{ message(e) }}</p>
            }
            <!-- The well-known hosts of module sources, one click each, for a format that fetches them (formats/terraform.md R-TF-017,
                 Q-TF-119): where the further hosts are entered, inside the details. -->
            @if (upstream().sources) {
              <quader-source-hosts [hosts]="hosts()" (chosen)="addSourceHosts($event)" />
            }
          </div>

          <div class="field">
            <label class="field-label" for="f-remote-cache-metadataTtlSeconds" i18n="@@upstream.metadata-ttl"
              >Metadata cache period in seconds</label
            >
            <input
              id="f-remote-cache-metadataTtlSeconds"
              class="text-input field-w-duration"
              type="text"
              inputmode="numeric"
              autocomplete="off"
              spellcheck="false"
              [value]="shown(upstream().metadataTtl, periodDefaults().metadataTtlSeconds)"
              [attr.aria-invalid]="invalid('/remote/cache/metadataTtlSeconds')"
              aria-describedby="d-remote-metadata-ttl"
              (input)="set({ metadataTtl: number($any($event.target).value) })"
              (focus)="periodFocused.set(true)"
              (blur)="periodFocused.set(false); leavePeriod('metadataTtl')"
            />
            @if (byPath()) {
              <p id="d-remote-metadata-ttl" class="hint" i18n="@@upstream.metadata-ttl.hint-files">
                How long a name the upstream redirects to another of its paths is kept before it is asked again.
              </p>
            } @else {
              <p id="d-remote-metadata-ttl" class="hint" i18n="@@upstream.metadata-ttl.hint-value">
                How long fetched metadata is served without asking the upstream again.
              </p>
            }
            @for (e of problems('/remote/cache/metadataTtlSeconds'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <div class="field">
            <label class="field-label" for="f-remote-cache-notFoundTtlSeconds" i18n="@@upstream.notfound-ttl"
              >Negative cache period in seconds</label
            >
            <input
              id="f-remote-cache-notFoundTtlSeconds"
              class="text-input field-w-duration"
              type="text"
              inputmode="numeric"
              autocomplete="off"
              spellcheck="false"
              [value]="shown(upstream().notFoundTtl, periodDefaults().notFoundTtlSeconds)"
              [attr.aria-invalid]="invalid('/remote/cache/notFoundTtlSeconds')"
              aria-describedby="d-remote-notfound-ttl"
              (input)="set({ notFoundTtl: number($any($event.target).value) })"
              (focus)="periodFocused.set(true)"
              (blur)="periodFocused.set(false); leavePeriod('notFoundTtl')"
            />
            <p id="d-remote-notfound-ttl" class="hint" i18n="@@upstream.notfound-ttl.hint-value">
              How long a "not found" answer of the upstream is remembered.
            </p>
            @for (e of problems('/remote/cache/notFoundTtlSeconds'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <!-- The artifact limit (R-REPO-040, Q-UI-1950): the format's own as the value in the field (Q-HF-11); empty is the
               installation's limit. -->
          <div class="field">
            <label class="field-label" for="f-remote-limits-maxArtifactBytes" i18n="@@upstream.max-artifact"
              >Largest file in bytes</label
            >
            <input
              id="f-remote-limits-maxArtifactBytes"
              class="text-input field-w-bytes"
              type="text"
              inputmode="numeric"
              autocomplete="off"
              spellcheck="false"
              [value]="shown(upstream().maxArtifactBytes, periodDefaults().maxArtifactBytes)"
              [attr.aria-invalid]="invalid('/remote/limits/maxArtifactBytes')"
              aria-describedby="d-remote-max-artifact"
              (input)="set({ maxArtifactBytes: number($any($event.target).value) })"
              (focus)="periodFocused.set(true)"
              (blur)="periodFocused.set(false)"
            />
            <p id="d-remote-max-artifact" class="hint" i18n="@@upstream.max-artifact.hint-installation"
              >A larger file of the upstream is refused before it is fetched. Empty: the installation's limit.</p
            >
            @for (e of problems('/remote/limits/maxArtifactBytes'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <!-- The pace of the upstream (R-REPO-3270): the preset's as the value in the field while the URL is on its host; empty is
               no limit. -->
          <div class="field">
            <label class="field-label" for="f-remote-limits-maxUpstreamRequestsPerMinute" i18n="@@upstream.pace"
              >Requests to the upstream per minute, at most</label
            >
            <input
              id="f-remote-limits-maxUpstreamRequestsPerMinute"
              class="text-input field-w-number"
              type="text"
              inputmode="numeric"
              autocomplete="off"
              spellcheck="false"
              [value]="upstream().requestsPerMinute ?? presetPace() ?? ''"
              [attr.aria-invalid]="invalid('/remote/limits/maxUpstreamRequestsPerMinute')"
              aria-describedby="d-remote-pace"
              (input)="set({ requestsPerMinute: number($any($event.target).value) })"
            />
            <p id="d-remote-pace" class="hint" i18n="@@upstream.pace.hint"
              >Requests beyond it wait for their turn, and what is stored is served at once. Remotes of the same upstream host share it. Empty: no limit.</p
            >
            @for (e of problems('/remote/limits/maxUpstreamRequestsPerMinute'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <!-- The cache's own expiry (storage.md R-STOR-045, the owner's O2 "b" of W-82): kept forever is the default and a value of the
               choice; a period stands in its field, with what it costs. -->
          <div class="field">
            <label class="field-label" for="f-remote-cache-unusedRetentionHours" i18n="@@upstream.unused">Remove cached content no client used</label>
            <div class="inline-fields">
              <select
                id="f-remote-cache-unusedRetentionHours"
                class="select-input unused-choice"
                [attr.aria-invalid]="invalid('/remote/cache/unusedRetentionHours')"
                (change)="set({ unusedRetentionDays: $any($event.target).value === 'after' ? 90 : null })"
              >
                <option value="never" [selected]="upstream().unusedRetentionDays === null" i18n="@@upstream.unused.never">Never: keep all cached content</option>
                <option value="after" [selected]="upstream().unusedRetentionDays !== null" i18n="@@upstream.unused.after">After a period without use</option>
              </select>
              @if (upstream().unusedRetentionDays !== null) {
                <input
                  class="text-input field-w-number"
                  type="text"
                  inputmode="numeric"
                  autocomplete="off"
                  spellcheck="false"
                  [attr.aria-label]="unusedDaysLabel"
                  [value]="upstream().unusedRetentionDays"
                  [attr.aria-invalid]="invalid('/remote/cache/unusedRetentionHours')"
                  (input)="set({ unusedRetentionDays: number($any($event.target).value) })"
                />
                <span i18n="@@upstream.unused.days">days</span>
              }
            </div>
            @if (upstream().unusedRetentionDays !== null) {
              <p class="hint warn-line">
                <span class="material-icons inline warn" aria-hidden="true">warning</span
                ><span i18n="@@repo.warning.unused-cache-removed">Cached content no client used for this period is removed. What the upstream no longer has cannot be fetched again.</span>
              </p>
            }
            @for (e of problems('/remote/cache/unusedRetentionHours'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <div class="field">
            <label class="check-row" for="f-remote-downloadOnProbe">
              <input
                id="f-remote-downloadOnProbe"
                type="checkbox"
                [checked]="upstream().downloadOnProbe"
                [attr.aria-invalid]="invalid('/remote/downloadOnProbe')"
                aria-describedby="d-remote-downloadOnProbe"
                (change)="set({ downloadOnProbe: $any($event.target).checked })"
              />
              @if (byPath()) {
                <span i18n="@@upstream.download-on-probe.files">Start the download when a file is asked for without its content</span>
              } @else {
                <span i18n="@@upstream.download-on-probe">Start the download when a version is asked for</span>
              }
            </label>
            <!-- A remote that keeps no copy downloads nothing ahead (Q-REPO-596): one true sentence for the state (Q-UI-2114). -->
            @if (keepsNoCopy()) {
              <p id="d-remote-downloadOnProbe" class="hint" data-testid="probe-no-copy" i18n="@@repo.no-copy.ahead">While this repository keeps no copy of downloaded artifacts, nothing is downloaded ahead.</p>
            } @else if (byPath()) {
              <p id="d-remote-downloadOnProbe" class="hint" i18n="@@upstream.download-on-probe.hint-files">
                A client that asks for a file with HEAD, without downloading it, starts its download in the background while it is within
                its limits; the download does not count against the client's limits.
              </p>
            } @else {
              <p id="d-remote-downloadOnProbe" class="hint" i18n="@@upstream.download-on-probe.hint">
                A client that asks for one version without downloading it, such as for an image's manifest, starts its download in the
                background while it is within its limits; the download does not count against the client's limits.
              </p>
            }
            @for (e of problems('/remote/downloadOnProbe'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <!-- A remote of a format without package names reads any path below its URL, so it reaches the private ranges only where an
               administrator allows it (R-GENERIC-033, Q-UI-2013); read-only, with who may set it, for anyone else. -->
          @if (upstream().privateAddresses !== null) {
            <div class="field">
              <label class="check-row" for="f-remote-privateAddresses">
                <input
                  id="f-remote-privateAddresses"
                  type="checkbox"
                  [checked]="upstream().privateAddresses"
                  [disabled]="privateRestricted()"
                  [attr.aria-invalid]="invalid('/remote/privateAddresses')"
                  aria-describedby="d-remote-privateAddresses"
                  (change)="set({ privateAddresses: $any($event.target).checked })"
                />
                <span i18n="@@upstream.private-addresses">Reach private addresses</span>
              </label>
              <p id="d-remote-privateAddresses" class="hint">
                <ng-container i18n="@@upstream.private-addresses.hint"
                  >Allows the upstream and its further hosts to be in a private network, such as 10.0.0.0/8 or 192.168.0.0/16.</ng-container
                >
                @if (privateRestricted()) {
                  &ngsp;<ng-container i18n="@@upstream.private-addresses.restricted"
                    >Only an administrator who may change the settings of every repository sets it.</ng-container
                  >
                }
              </p>
              @for (e of problems('/remote/privateAddresses'); track $index) {
                <p class="field-error">{{ message(e) }}</p>
              }
            </div>
          }

          <!-- The outbound proxy (R-REPO-037, Q-UI-2081): the installation default as the value in the field, no proxy, or a named proxy
               of Settings › Outbound proxies; read-only, with who may set it, for an Owner without repositories:write-config (Q-REPO-128). -->
          <div class="field">
            <label class="field-label" for="f-remote-outboundProxy" i18n="@@upstream.proxy">Outbound proxy</label>
            <div class="inline-fields">
              <select
                id="f-remote-outboundProxy"
                class="select-input proxy-choice"
                [disabled]="proxyRestricted()"
                [attr.aria-invalid]="invalid('/remote/outboundProxy')"
                aria-describedby="d-remote-outboundProxy"
                (change)="chooseProxy($any($event.target).value)"
              >
                @for (o of proxyOptions(); track o.value) {
                  <option [value]="o.value" [selected]="o.value === proxyValue()">{{ o.label }}</option>
                }
              </select>
            </div>
            <p id="d-remote-outboundProxy" class="hint">
              <ng-container i18n="@@upstream.proxy.hint">The installation default is the proxy an administrator set for remote repositories, or none.</ng-container>
              @if (proxyRestricted()) {
                &ngsp;<ng-container i18n="@@upstream.proxy.restricted">Only an administrator who may change the settings of every repository chooses another.</ng-container>
              } @else if (canListProxies()) {
                &ngsp;<a routerLink="/admin/settings/outbound-proxies" i18n="@@upstream.proxy.manage">Outbound proxies</a>
              }
            </p>
            @for (e of problems('/remote/outboundProxy'); track $index) {
              <p class="field-error">{{ message(e) }}</p>
            }
          </div>

          <!-- Who Quader says it is to the upstream: the client certificate and the custom headers, one group, so that the manual's
               picture of them is one element (docs-shots.ts, remote-client-certificate). -->
          <div class="upstream-grid upstream-identity">
            <!-- The client certificate (R-REPO-034, Q-UI-2103): none as the value in the field, or a certificate of Settings › Client
                 certificates; read-only, with who may set it, for an Owner without repositories:write-config (Q-REPO-586). -->
            <div class="field">
              <label class="field-label" for="f-remote-clientCertificate" i18n="@@upstream.client-certificate">Client certificate</label>
              <div class="inline-fields">
                <select
                  id="f-remote-clientCertificate"
                  class="select-input certificate-choice"
                  [disabled]="proxyRestricted()"
                  [attr.aria-invalid]="invalid('/remote/clientCertificate')"
                  aria-describedby="d-remote-clientCertificate"
                  (change)="set({ clientCertificate: $any($event.target).value })"
                >
                  @for (o of certificateOptions(); track o.value) {
                    <option [value]="o.value" [selected]="o.value === upstream().clientCertificate">{{ o.label }}</option>
                  }
                </select>
              </div>
              @if (unmatchedCertificate(); as u) {
                <p class="hint warn-line">
                  <span class="material-icons inline warn" aria-hidden="true">warning</span
                  ><span i18n="@@upstream.client-certificate.unmatched">Presented only to {{ u.hosts }}, not to the upstream host {{ u.host }}: choose another certificate or none.</span>
                </p>
              }
              <p id="d-remote-clientCertificate" class="hint">
                <ng-container i18n="@@upstream.client-certificate.hint">Presented to an upstream that asks who connects (mutual TLS).</ng-container>
                @if (proxyRestricted()) {
                  &ngsp;<ng-container i18n="@@upstream.client-certificate.restricted">Only an administrator who may change the settings of every repository chooses one.</ng-container>
                } @else if (canListProxies()) {
                  &ngsp;<a routerLink="/admin/settings/client-certificates" i18n="@@upstream.client-certificate.manage">Client certificates</a>
                }
              </p>
              @for (e of problems('/remote/clientCertificate'); track $index) {
                <p class="field-error">{{ message(e) }}</p>
              }
            </div>

            <!-- The custom headers (R-REPO-036): sent where the credential goes; a sensitive value is write-only, a stored one kept while
                 nothing is typed. -->
            <div class="field" role="group" aria-labelledby="upstream-headers-label" [id]="headersId">
              <span id="upstream-headers-label" class="field-label" i18n="@@upstream.headers">Custom headers</span>
              <p class="hint" i18n="@@upstream.headers.hint">Sent with every request to the upstream and to the hosts that receive the credential.</p>
              @for (h of upstream().headers; track $index; let i = $index) {
                <div class="header-row" [id]="'f-remote-headers-' + i + '-row'">
                  <label class="visually-hidden" [for]="'f-remote-headers-' + i + '-name'" i18n="@@upstream.headers.name">Header name</label>
                  <input
                    class="text-input field-w-bytes"
                    type="text"
                    autocomplete="off"
                    spellcheck="false"
                    translate="no"
                    [placeholder]="headerNamePlaceholder"
                    [id]="'f-remote-headers-' + i + '-name'"
                    [value]="h.name"
                    [attr.aria-invalid]="invalid('/remote/headers/' + i + '/name')"
                    (input)="setHeader(i, { name: $any($event.target).value })"
                  />
                  <label class="visually-hidden" [for]="'f-remote-headers-' + i + '-value'" i18n="@@upstream.headers.value">Header value</label>
                  <input
                    class="text-input field-w-bytes"
                    autocomplete="off"
                    spellcheck="false"
                    translate="no"
                    [type]="h.sensitive ? 'password' : 'text'"
                    [placeholder]="h.sensitive && h.stored ? storedPlaceholder : ''"
                    [id]="'f-remote-headers-' + i + '-value'"
                    [value]="h.value"
                    [attr.aria-invalid]="invalid('/remote/headers/' + i + '/value')"
                    (input)="setHeader(i, { value: $any($event.target).value })"
                  />
                  <label class="check-row" [for]="'f-remote-headers-' + i + '-sensitive'">
                    <input
                      type="checkbox"
                      [id]="'f-remote-headers-' + i + '-sensitive'"
                      [checked]="h.sensitive"
                      (change)="setHeader(i, { sensitive: $any($event.target).checked, stored: false })"
                    />
                    <span i18n="@@upstream.headers.sensitive">Sensitive</span>
                  </label>
                  <button class="btn btn-tertiary" type="button" (click)="removeHeader(i)">
                    <ng-container i18n="@@upstream.headers.remove">Remove</ng-container><span class="visually-hidden">&ngsp;{{ h.name }}</span>
                  </button>
                </div>
                @for (e of problems('/remote/headers/' + i); track $index) {
                  <p class="field-error">{{ message(e) }}</p>
                }
              } @empty {
                <p class="hint" i18n="@@upstream.headers.none">No custom header.</p>
              }
              <div>
                <button class="btn btn-default" type="button" (click)="addHeader()">
                  <ng-container i18n="@@upstream.headers.add">Add header</ng-container>
                </button>
              </div>
              @if (listProblem('/remote/headers'); as e) {
                <p class="field-error">{{ message(e) }}</p>
              }
            </div>
          </div>

          <!-- The access to the sources the upstream's documents name on other hosts, for a format that has it (formats/terraform.md
               R-TF-017, Q-TF-105 to Q-TF-107): an expert's setting, so it stays in the details. -->
          @if (upstream().sources; as sources) {
            <quader-source-access [sources]="sources" [addressDiffers]="addressDiffers()" [fieldErrors]="fieldErrors()" (sourcesChange)="setSources($event)" />
          }

          @if (edit()) {
            <div class="field">
              <label class="check-row" for="f-remote-availability-mode">
                <input
                  id="f-remote-availability-mode"
                  type="checkbox"
                  [checked]="upstream().offline"
                  [attr.aria-invalid]="invalid('/remote/availability/mode')"
                  aria-describedby="d-remote-offline"
                  (change)="set({ offline: $any($event.target).checked })"
                />
                <span i18n="@@upstream.offline">Offline</span>
              </label>
              <p id="d-remote-offline" class="hint" i18n="@@upstream.offline.hint">
                The upstream is not contacted: clients get what is already stored.
              </p>
              @for (e of problems('/remote/availability/mode'); track $index) {
                <p class="field-error">{{ message(e) }}</p>
              }
            </div>
          }
        </div>
      </quader-disclosure>
    </section>
  `,
  styles: `
    .upstream {
      margin-block-start: var(--quader-space-6);
    }
    .inline-fields {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2);
    }
    .header-row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-2);
    }
    .certificate-choice,
    .proxy-choice,
    .unused-choice {
      inline-size: auto;
      max-inline-size: 100%;
    }
    .warn-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .upstream > .hint {
      margin-block: 0 var(--quader-space-4);
    }
    .test-result {
      max-inline-size: var(--quader-settings-measure);
    }
    .upstream-grid {
      display: grid;
      grid-template-columns: minmax(0, var(--quader-settings-measure));
      gap: var(--quader-space-4);
    }
    .upstream-grid .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    .upstream-grid.details {
      padding-block: var(--quader-space-2) var(--quader-space-4);
    }
    .presets {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .central {
      margin: var(--quader-space-2) 0 0;
    }
    .preset[aria-pressed='true'] {
      background: var(--quader-accent-container);
      color: var(--quader-on-accent-container);
      border-color: var(--quader-accent);
      font-weight: 600;
    }
    .host-row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-4);
      margin-block-end: var(--quader-space-2);
    }
    .host-row .text-input {
      flex: 0 1 var(--quader-field-width-name);
    }
    .test {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-4) var(--quader-space-2);
    }
    /* The global hint's top margin would push the sentence 1.3 px below the middle of Test connection (R-UI-175). */
    .test > .hint {
      margin: 0;
    }
    .allow {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-2);
    }
    .allow p {
      margin: 0;
      overflow-wrap: anywhere;
    }
    .try-file {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-2);
    }
    .try-file p {
      margin: 0;
    }
    /* Below a passed test, apart from its Copy report. */
    .test-result + .try-file,
    .test-result + .asked-setting {
      margin-block-start: var(--quader-space-3);
    }
    /* The field stands alone in its row, without a hint under it: the button is level with the field itself. */
    .try-file .field-action-row > .btn {
      margin-block-end: 0;
    }
    .asked-setting {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-2);
    }
    .asked-setting p {
      margin: 0;
    }
    .offer-facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      column-gap: var(--quader-space-4);
      margin: 0;
    }
    .offer-facts dd {
      grid-column: 2;
      margin: 0;
      overflow-wrap: anywhere;
    }
    /* A fingerprint that wraps keeps its copy button on its first line (R-UI-175, .on-line), as hash-details.ts does. */
    .offer-facts .fingerprint {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    .offer-facts .fingerprint code {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .unchecked-body {
      display: grid;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    .unchecked-body p {
      margin: 0;
    }
    .asked-actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .allow .btn {
      max-inline-size: 100%;
      white-space: normal;
      overflow-wrap: anywhere;
      text-align: start;
    }
    /* The details are the app's one disclosure, as a fold inside the section (Q-UI-552). */
    .upstream-details {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class UpstreamSettings {
  private readonly api = inject(RepositoriesApi);
  private readonly proxiesApi = inject(OutboundProxiesApi);
  private readonly certificatesApi = inject(ClientCertificatesApi);
  private readonly locale = inject(LOCALE_ID);
  private readonly session = inject(SessionStore);
  private readonly injector = inject(Injector);

  /** The form of the repository; the section edits `upstream`. */
  readonly form = model.required<RepositoryForm>();
  readonly format = input.required<FormatDescriptor>();
  /** The project the upstream is tested in: the test runs inside a project (`POST /projects/{project}/upstream-tests`). */
  readonly project = input.required<string>();
  /** Server field problems by pointer (`ApiError.fieldErrors`). */
  readonly fieldErrors = input<ReadonlyMap<string, FieldProblem>>(new Map());
  /** The `repository` document of `getRepositoryDefaults` (R-REPO-063) when the form read it: its remote's periods are the defaults shown. */
  readonly defaults = input<Readonly<Record<string, unknown>> | null>(null);
  /** The settings page of a stored repository: Offline is offered (R-UI-082, R-UI-083). */
  readonly edit = input(false);
  /** The stored remote passes its artifacts through (`remote.cache.storeArtifacts` false, R-REPO-044): nothing is downloaded ahead. */
  readonly keepsNoCopy = input(false);
  /** The form was sent: a missing URL shows its error whether or not the field was left (R-UI-086). */
  readonly submitted = input(false);
  /**
   * The creation form's: the keys of the format's well-known repositories that are active and that the caller reads (R-UI-191).
   * While the chosen preset's is one of them, a line under the presets names it and leads to a new virtual repository.
   */
  readonly central = input<ReadonlySet<string>>(new Set());
  /**
   * The creation form's: the installation's registry presets of the format (`registryPresets` of R-REPO-063, R-REPO-076), offered as
   * the group **Registries of this installation** after the well-known ones (Q-UI-907). The settings page passes none.
   */
  readonly own = input<readonly RegistryPresetChoice[]>([]);
  /**
   * The place shows the format's settings (the creation form's advanced settings, the settings page's format section): a failed stage
   * that asks for one of them leads to its field (Q-UI-2378).
   */
  readonly formatFields = input(false);
  /** A field of the format's settings is to be shown: the place opens the closed region that holds the control of this id. */
  readonly reveal = output<string>();
  /** A row of a list was removed, as the form showed it: its refusal leaves and those below move up (`ApiError.removeRow`, Q-UI-142890). */
  readonly rowRemoved = output<RemovedRow>();
  /**
   * What the saved remote stored of its upstream's signatures that no key checks (api-and-ui.md Q-UI-2379): the settings page passes the
   * answer of `GET …/upstream-signatures`, the creation form none.
   */
  readonly uncheckedSignature = input<UpstreamSignatures | null>(null);
  /** Who confirmed the terms of the upstream's provider (R-REPO-062): the settings page's, the creation form has none. */
  readonly termsConfirmation = input<TermsConfirmation | null>(null);
  /** The installation's formats, which name the registry of a confirmation. */
  readonly formats = input<readonly FormatDescriptor[]>([]);
  /** The router commands and the query of the form of a new virtual repository of the same format. */
  readonly virtualLink = input<readonly string[]>([]);
  readonly virtualQuery = input<Readonly<Record<string, string>>>({});

  protected readonly sectionId = UPSTREAM_SECTION_ID;
  protected readonly hostsId = controlIdOf('/remote/extraHosts');
  protected readonly authModes: readonly UpstreamAuthMode[] = ['none', 'basic', 'bearer'];

  protected readonly testing = signal(false);
  /** The test as it runs (R-UI-288): its stages arrive one by one; the last test's whole result once it ended. */
  protected readonly testRun = signal<ConnectionTestRun>(NO_RUN);
  protected readonly testedAt = signal(new Date());
  private testAbort: AbortController | null = null;
  // A test still running when the section goes is cancelled: its stream ends with the request.
  private readonly cancelOnDestroy = inject(DestroyRef).onDestroy(() => this.testAbort?.abort());
  protected readonly failure = signal<ApiError | null>(null);
  /** The user opened or closed Upstream details; a field error inside it opens it whatever this says. */
  protected readonly detailsOpened = signal(false);
  private readonly urlLeft = signal(false);

  protected readonly upstream = computed(() => this.form().upstream);
  /** The address differs from the stored one, so the save asks for the sealed password again (Q-REPO-503). */
  protected readonly askedAgain = computed(() => passwordAskedAgain(this.upstream()));
  /** The same of the stored keys of the module sources (Q-REPO-740). */
  protected readonly addressDiffers = computed(() => addressDiffers(this.upstream()));
  protected readonly proposed = computed(() => upstreamDefaultsOf(this.format(), this.remoteDefaults(), this.own()));
  /** A cache period's field has the focus. */
  protected readonly periodFocused = signal(false);
  /** The defaults the period fields show: one that arrives while the person is in one of them waits until it is left (Q-UI-702). */
  protected readonly periodDefaults = heldWhileFocused(this.proposed, this.periodFocused);
  protected readonly presets = computed<readonly UpstreamPreset[]>(() => this.format().upstreamPresets);
  protected readonly hosts = computed(() => shownHosts(this.upstream(), this.proposed()));
  /** The pace of the preset on the URL's host, the field's value until the person sets their own (R-REPO-3270). */
  protected readonly presetPace = computed(() => presetPace(this.presets(), effectiveUrl(this.upstream(), this.proposed())));

  private readonly remoteDefaults = computed(() => {
    const r = this.defaults()?.['remote'];
    return typeof r === 'object' && r !== null ? (r as Readonly<Record<string, unknown>>) : null;
  });

  protected readonly detailsOpen = computed(
    () =>
      this.detailsOpened() ||
      [...this.fieldErrors().keys()].some((p) => DETAIL_POINTERS.some((d) => p === d || p.startsWith(`${d}/`))),
  );

  /** The terms of the chosen preset's registry, where they bound what the repository may keep (R-TF-018, Q-TF-13). */
  protected readonly termsOf = computed(() => {
    const chosen = this.presets().find((p) => this.pressed(p));
    return chosen ? presetTermsText(chosen.id) : null;
  });

  /** That the chosen preset's releases get no security updates any more (Q-DEB-105280). */
  protected readonly endedOf = computed(() => (this.presets().find((p) => this.pressed(p))?.oldReleases ? oldReleasesText() : null));

  /** The terms the chosen preset's provider attaches to its use through a proxy (R-REPO-062), null for a preset without. */
  protected readonly providerTerms = computed(() => this.presets().find((p) => this.pressed(p))?.terms ?? null);

  /** The chosen preset's well-known repository, where it is active and read (R-UI-191); never on the settings page. */
  protected readonly centralOf = computed(() => {
    if (this.edit()) return null;
    const chosen = this.presets().find((p) => this.pressed(p));
    return chosen && this.central().has(chosen.id) ? { displayName: chosen.displayName, name: upstreamName(chosen.id) } : null;
  });

  /** A format without presets needs the URL: once the field was left empty, it says what to type (R-UI-086). */
  protected readonly urlError = computed(
    () => (this.urlLeft() || this.submitted()) && this.presets().length === 0 && this.upstream().url.trim() === '',
  );

  /**
   * "The credential is sent to registry.gitlab.com and gitlab.com." (R-UI-082): the sentence around its hosts, which stand as values
   * of running text (Q-UI-1213).
   */
  protected readonly credentialLine = computed(() => {
    const hosts = credentialHosts(this.upstream(), this.proposed());
    if (hosts.length === 0) return null;
    return { hosts, ...aroundValue((list) => $localize`:@@upstream.credential-hosts:The credential is sent to ${list}:hosts:.`) };
  });

  /** The stage the last test failed at, null while it runs and after it passed. */
  private readonly failedStage = computed(() => this.testRun().result?.stages.find((s) => s.state === 'failed') ?? null);

  /** The host of a token service the repository may not reach, which the user may allow (R-UI-082, Q-UI-346). */
  protected readonly foreignTokenHost = computed(() => {
    const s = this.failedStage();
    return s?.reason === 'token_service_not_allowed' ? (s.facts.find((f) => f.name === 'tokenService')?.value ?? null) : null;
  });

  /**
   * The setting the failed stage asks for and the value it offers for it, where the place shows the format's fields (Q-UI-2378): an
   * RPM upstream that signs while the form holds no keys, with the key of its repomd.xml.key (formats/rpm.md Q-RPM-94, Q-RPM-95), or keys
   * that have expired (Q-RPM-1873). A test that passed without keys may offer the ones Quader ships (Q-DEB-76170), one of an Alpine tree
   * without named directories those it found (Q-APK-108080). A failed stage leads nobody to a setting they may not change.
   */
  protected readonly askedSetting = computed(() => {
    const given = this.testRun().result?.stages.find((stage) => stage.state === 'passed' && stage.offer)?.offer;
    if (given && this.formatFields() && this.testRun().result?.passed) return { setting: given.setting, offer: given, reason: null };
    const s = this.failedStage();
    const setting = s?.reason ? settingAsked(s.reason, this.format().name) : undefined;
    if (!this.formatFields() || !s || setting === undefined || (setting === APK_DIRECTORIES && this.writeRestricted())) return null;
    return { setting, offer: s.offer?.setting === setting ? s.offer : null, reason: s.reason };
  });

  /**
   * The notice that the upstream signs while no key checks it (Q-UI-2379): while some stored root signs, the form holds no value at the
   * keys' setting and no failed stage of a test already asks for it.
   */
  protected readonly uncheckedNotice = computed(() => {
    const u = this.uncheckedSignature();
    if (!u || u.uncheckedRoots.length === 0 || this.askedSetting() !== null) return null;
    const member = u.setting.split('/').slice(2).join('/');
    const held = this.form().formatMember[member];
    return typeof held === 'string' && held.trim() !== '' ? null : u;
  });

  protected readonly apkDirectories = APK_DIRECTORIES;
  protected readonly writeRestricted = computed(() => !this.session.has('repositories:write-config'));
  /** A mirror that keeps no directory whole: it stores the packages its include patterns name, from the remote's directories. */
  protected readonly storesNamedOnly = computed(() => {
    const kept = valueAt(this.form().formatMember, ['mirror', 'directories']);
    return this.form().remoteMode === 'mirror' && !(Array.isArray(kept) && kept.length > 0);
  });

  protected readonly keysExpired = KEYS_EXPIRED;
  protected readonly releaseExpired = RELEASE_EXPIRED;
  protected readonly acceptExpiredHint = acceptExpiredHint;
  protected readonly acceptExpiredReleasesHint = acceptExpiredReleasesHint;

  /** The preset whose keys hold an offered key Quader ships (Q-RPM-100), null for a key of the upstream's own file. */
  protected shippedWith(offer: ConnectionTestOffer): string | null {
    return offer.facts.find((f) => f.name === 'shippedWith')?.value ?? null;
  }

  /** The offer is a keyring of several keys, which Quader ships (Q-DEB-76170). */
  protected severalKeys(offer: ConnectionTestOffer): boolean {
    return Number(offer.facts.find((f) => f.name === 'offeredKeys')?.value ?? 1) > 1;
  }

  /** An offer's facts with their words, the preset that ships the key and the number of keys left to the sentence above them; the creation date (a day, YYYY-MM-DD, which Angular reads as that local day) in the reader's form. */
  protected offerFacts(offer: ConnectionTestOffer): readonly { name: string; label: string; value: string }[] {
    return offer.facts.filter((f) => f.name !== 'shippedWith' && f.name !== 'offeredKeys').map((f) => ({
      name: f.name,
      label: factLabel(f.name),
      value: f.name === 'created' ? formatTime(f.value, { part: 'date', zone: 'UTC' }) : f.value,
    }));
  }

  /**
   * Puts the offered value, or list of values, in its field and tests again (Q-RPM-95): the person's click is the only way it gets there. The place opens
   * the region of the field, so the value is seen where it is kept; the focus stays with the test, whose stage now says which key
   * verified. The key came with the test of a folder where one was named, so the next test asks that folder again (Q-RPM-27630).
   */
  protected async useOffer(offer: ConnectionTestOffer): Promise<void> {
    const member = offer.setting.split('/').slice(2).join('/');
    this.form.update((f) => ({ ...f, formatMember: { ...f.formatMember, [member]: offer.values ?? offer.value } }));
    this.reveal.emit(controlIdOf(offer.setting));
    await this.test(this.testedPath());
  }

  /** Opens the region of the setting's field and moves the focus there (Q-UI-2378). */
  protected openSetting(setting: string): void {
    const id = controlIdOf(setting);
    this.reveal.emit(id);
    afterNextRender(() => this.focusField(id), { injector: this.injector });
  }

  /** Focuses a field; one whose long text stands folded (format-settings.ts, a key file) is unfolded first, for a folded field takes no focus; a fold beside the field stays. */
  private focusField(id: string): void {
    const field = document.getElementById(id);
    const fold = field?.closest('quader-disclosure')?.querySelector<HTMLElement>('.inline-toggle[aria-expanded="false"]');
    const region = document.getElementById(fold?.getAttribute('aria-controls') ?? '');
    if (!fold || !region?.contains(field)) return void field?.focus();
    fold.click();
    afterNextRender(() => field?.focus(), { injector: this.injector });
  }

  /** A preset is pressed while the URL the repository would use is its URL, compared as the server stores URLs (Q-UI-345). */
  protected pressed(p: Pick<UpstreamPreset, 'url'>): boolean {
    const url = effectiveUrl(this.upstream(), this.proposed());
    return url !== null && normalizedUrl(url.trim()) === normalizedUrl(p.url);
  }

  protected choose(p: Pick<UpstreamPreset, 'url'>): void {
    this.set({ url: p.url });
  }

  /** An emptied URL of a format with presets shows the default preset's again when it is left (R-UI-084). */
  protected leaveUrl(): void {
    this.urlLeft.set(true);
    const def = this.proposed().url;
    if (this.upstream().url.trim() === '' && def !== null) this.set({ url: def });
  }

  protected authLabel(mode: UpstreamAuthMode): string {
    return upstreamAuthLabel(mode);
  }

  protected problems(pointer: string): readonly FieldProblem[] {
    return problemsAt(this.fieldErrors(), pointer);
  }

  protected invalid(pointer: string): 'true' | null {
    return this.problems(pointer).length > 0 ? 'true' : null;
  }

  protected message(problem: FieldProblem): string {
    return fieldMessage(problem);
  }

  /**
   * A period shows its default while it holds none: the default is a value in the field (R-UI-084). A field the user empties
   * stays empty while it is edited (the form holds '', which is written as the default) and shows the default again once left. The
   * largest file starts the same way; emptied it stays empty, the installation's limit (Q-UI-1950).
   */
  protected shown(value: number | string | null, fallback: number | null): string {
    const v = value ?? fallback;
    return v === null ? '' : String(v);
  }

  protected readonly unusedDaysLabel = $localize`:@@upstream.unused.days-label:Days without use`;

  protected number(text: string): number | string {
    const v = numberOrText(text);
    return v === undefined ? '' : (v as number | string);
  }

  protected leavePeriod(member: 'metadataTtl' | 'notFoundTtl'): void {
    if (this.upstream()[member] === '') this.set({ [member]: null });
  }

  /** A format without package names (Q-REPO-545): its words speak of files, and its test may name one (Q-UI-2009). */
  protected readonly byPath = computed(() => withoutPackageNames(this.format()));
  /**
   * Who may not set `remote.privateAddresses` reads it (R-GENERIC-033): only a holder of `repositories:write-config` sets it; an Owner
   * keeps a stored value while the URL and the further hosts stay.
   */
  protected readonly privateRestricted = computed(() => !this.session.has('repositories:write-config'));

  /** Who may not choose another proxy keeps the installation default, or reads what an administrator chose (Q-REPO-128). */
  protected readonly proxyRestricted = computed(() => !this.session.has('repositories:write-config'));
  /** The named proxies are read with settings:read; a chooser without it sees the stored name alone. */
  protected readonly canListProxies = computed(() => !this.proxyRestricted() && this.session.has('settings:read'));
  private readonly proxies = resource({
    params: () => (this.canListProxies() ? true : undefined),
    loader: () => this.proxiesApi.list(),
  });
  /** The select's value: `default`, `direct` or `named:<name>`. */
  protected readonly proxyValue = computed(() => {
    const u = this.upstream();
    return u.proxyMode === 'named' ? `named:${u.proxyName}` : u.proxyMode;
  });
  protected readonly proxyOptions = computed(() => {
    const names = (valueOf(this.proxies) ?? []).map((p) => p.name);
    const stored = this.upstream().proxyMode === 'named' ? this.upstream().proxyName : '';
    if (stored !== '' && !names.includes(stored)) names.push(stored);
    return [
      { value: 'default', label: upstreamProxyLabel({ mode: 'default' }) },
      { value: 'direct', label: upstreamProxyLabel({ mode: 'direct' }) },
      ...names.sort().map((n) => ({ value: `named:${n}`, label: n })),
    ];
  });

  /** The client certificates are read with settings:read, by who may choose one; anyone else sees the stored name alone. */
  private readonly certificates = resource({
    params: () => (this.canListProxies() ? true : undefined),
    loader: () => this.certificatesApi.list(),
  });
  /** The certificates that fit the upstream's host, each with its hosts; a stored one that fits none stays, marked (Q-UI-2117). */
  protected readonly certificateOptions = computed(() =>
    certificateChoices(valueOf(this.certificates) ?? [], this.upstream().clientCertificate, this.upstream().url, {
      none: $localize`:@@upstream.client-certificate.none:None`,
      notFor: (host) => $localize`:@@upstream.client-certificate.not-for:not for ${host}:host:`,
    }),
  );
  /** The chosen certificate where the upstream's host is outside its hosts, which the save refuses (Q-REPO-593); null otherwise. */
  protected readonly unmatchedCertificate = computed(() => {
    const chosen = this.upstream().clientCertificate;
    const o = this.certificateOptions().find((x) => x.value === chosen && x.unmatched);
    const c = o && (valueOf(this.certificates) ?? []).find((x) => x.name === chosen);
    return c ? { hosts: c.hosts.join(', '), host: upstreamHost(this.upstream().url) } : null;
  });
  protected readonly headersId = controlIdOf('/remote/headers');
  protected readonly headerNamePlaceholder = 'X-Api-Key';
  protected readonly storedPlaceholder = $localize`:@@upstream.headers.stored:Stored; type to replace`;

  protected setHeader(i: number, change: Partial<UpstreamHeader>): void {
    this.set({ headers: this.upstream().headers.map((h, j) => (j === i ? { ...h, ...change } : h)) });
  }

  protected removeHeader(i: number): void {
    this.set({ headers: this.upstream().headers.filter((_, j) => j !== i) });
    this.rowRemoved.emit({ list: '/remote/headers', index: i });
  }

  protected addHeader(): void {
    this.set({ headers: [...this.upstream().headers, { name: '', value: '', sensitive: false, stored: false }] });
  }

  /** The refusal of a list as a whole (too many entries); an entry's own stands at its row alone, said once (Q-UI-1149). */
  protected listProblem(pointer: string): FieldProblem | undefined {
    return this.fieldErrors().get(pointer);
  }

  protected chooseProxy(value: string): void {
    if (value.startsWith('named:')) this.set({ proxyMode: 'named', proxyName: value.slice('named:'.length) });
    else this.set({ proxyMode: value === 'direct' ? 'direct' : 'default', proxyName: '' });
  }
  /** What the test tries below the address, in the format's words: a file, a folder that holds the format's probe resource, or a suite. */
  protected readonly tried = computed(() => triedWords(this.format()));
  /** The file or folder **Try a file** tests; kept while the section's fields change, so the next test can try it again. */
  protected readonly filePath = signal('');
  /** The file the last test named; null for the address itself. */
  private readonly testedPath = signal<string | null>(null);
  private readonly fileTested = computed(() => this.testedPath() !== null);
  /**
   * The folder's test was refused as a file server refuses a folder: `403` or `404` of the upstream, which fails the stage Credential or
   * Format (Q-UI-2009).
   */
  protected readonly folderRefused = computed(() => {
    const s = this.failedStage();
    const status = s?.exchange?.status;
    return !this.fileTested() && (s?.name === 'credential' || s?.name === 'format') && (status === 403 || status === 404);
  });
  /** The stage Signature was skipped, for the test asked the address and no file the upstream signs (Q-DEB-76160). */
  protected readonly nothingSigned = computed(
    () => this.testRun().result?.stages.some((s) => s.state === 'skipped' && s.reason === 'nothing_signed_asked') ?? false,
  );
  /** **Try a file** with the result: after a folder's refusal, a skipped check of the signature, or a test of a file, so another can be tried. */
  protected readonly tryFile = computed(
    () =>
      (this.byPath() || !!this.format().folderProbe) &&
      (this.folderRefused() || this.nothingSigned() || (this.fileTested() && this.testRun().result !== null)),
  );

  /** The token field of a format whose upstream takes a token alone (R-HF-014); null for the choice of Authentication. */
  protected readonly token = computed(() => upstreamTokenWords(this.format().name));

  /** A typed password; of a token-only format a typed token chooses bearer authentication and an empty field none, unless one is stored. */
  protected setPassword(password: string): void {
    if (!this.token()) {
      this.set({ password });
      return;
    }
    const kept = this.upstream().passwordStored !== 'none' && !this.upstream().clearPassword;
    this.set({ password, authMode: password !== '' || kept ? 'bearer' : 'none' });
  }

  /** Remove the stored password; of a token-only format the repository then authenticates no more. */
  protected clearPassword(clear: boolean): void {
    if (!this.token()) {
      this.set({ clearPassword: clear });
      return;
    }
    this.set({ clearPassword: clear, authMode: clear && this.upstream().password === '' ? 'none' : 'bearer' });
  }

  protected setHost(i: number, change: Partial<UpstreamHost>): void {
    this.setHosts(this.hosts().map((h, j) => (j === i ? { ...h, ...change } : h)));
  }

  protected removeHost(i: number): void {
    this.setHosts(this.hosts().filter((_, j) => j !== i));
    this.rowRemoved.emit({ list: '/remote/extraHosts', index: i });
  }

  protected addHost(): void {
    this.setHosts([...this.hosts(), { pattern: '', sendCredentials: false }]);
  }

  /**
   * Allow a token service the test found on a host the repository may not reach (Q-UI-346): the host becomes a further host,
   * receiving the credential when the repository has one, and the test runs again. The click is the user's consent to the host
   * the upstream named (H-610).
   */
  protected async allow(host: string): Promise<void> {
    for (let i = this.hosts().length - 1; i >= 0; i--) {
      if (this.hosts()[i]!.pattern.trim().toLowerCase() === host) this.removeHost(i);
    }
    this.setHosts([...this.hosts(), { pattern: host, sendCredentials: this.upstream().authMode !== 'none' }]);
    await this.test();
  }

  /** Adds the hosts of a well-known module source that are not listed yet (R-TF-017, Q-TF-119). */
  protected addSourceHosts(choice: SourceHostChoice): void {
    this.setHosts(withSourceHosts(this.hosts(), choice));
  }

  private setHosts(hosts: readonly UpstreamHost[]): void {
    this.set({ extraHosts: hosts });
  }

  /** A change of the settings makes an earlier test result stale: it goes. */
  /** A change of remote.sources, merged into the form's current one. */
  protected setSources(change: Partial<UpstreamSources>): void {
    const current = this.upstream().sources;
    if (current) this.set({ sources: { ...current, ...change } });
  }

  protected set(change: Partial<UpstreamForm>): void {
    this.testAbort?.abort();
    this.testRun.set(NO_RUN);
    this.failure.set(null);
    this.form.update((f) => ({ ...f, upstream: { ...f.upstream, ...change } }));
  }

  /** Runs the test on the file named below the URL (Q-UI-2009, Q-REPO-546), or in the folder named (Q-RPM-27630). */
  protected async testFile(): Promise<void> {
    const path = this.filePath().trim();
    if (path === '') return;
    await this.test(probePathOf(path, this.format().folderProbe));
  }

  protected async test(path: string | null = null): Promise<void> {
    if (this.testing()) return;
    this.testing.set(true);
    this.testRun.set(NO_RUN);
    this.failure.set(null);
    this.testedPath.set(path);
    const abort = new AbortController();
    this.testAbort = abort;
    try {
      const body = upstreamTestBody(this.upstream(), this.format(), this.own(), path, this.form().formatMember);
      const result = await this.api.testUpstream(this.project(), body, (run) => this.testRun.set(run), abort.signal);
      this.testRun.set(finishedRun(result));
      this.testedAt.set(new Date());
    } catch (e) {
      if (!abort.signal.aborted) {
        this.testRun.set(NO_RUN);
        this.failure.set(asApiError(e));
      }
    } finally {
      this.testing.set(false);
      this.testAbort = null;
    }
  }
}
