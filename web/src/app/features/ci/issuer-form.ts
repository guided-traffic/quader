import { Component, DestroyRef, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { Checkbox } from '../../shared/ui/checkbox';
import { Disclosure } from '../../shared/ui/disclosure';
import { CI_NAME_PATTERN, CiApi, CiIssuer, CiIssuerCreate, CiIssuerInput, CiIssuerKind, CiProfile } from '../../api/ci-api';
import { ConnectionTestRun, NO_RUN, finishedRun } from '../../api/connection-test';
import { ApiError } from '../../api/problem';
import { CiAccountsApi, CiProvider } from '../../api/ci-accounts-api';
import { providerHost } from '../../shared/ci-account-words';
import { Versioned } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { ServerAddress } from '../../core/server-address';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { SettlesOnEdit } from '../../shared/field-edit';
import { fieldErrorAt } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { changedMembers, overwriteBody } from './ci-common';
import { splitValues } from './ci-model';
import { profileOf } from './ci-profiles';
import { ciHostLabel, ciKindLabel, ciParamLabel, ciRecipeLabel } from './ci-system-names';
import { Busy } from '../../shared/ui/busy';
import { ConnectionTest } from '../../shared/ui/connection-test';
import { Help } from '../../shared/ui/help';
import { AgentMark } from '../../shared/agent-fill';
import { FillField, agentFill, flag, lineList, text, unless, whole } from '../../shared/agent-fill-map';

const ALGORITHMS = ['RS256', 'RS384', 'RS512', 'PS256', 'PS384', 'PS512', 'ES256', 'ES384', 'EdDSA'] as const;

/** The lines of a list field: one entry per line, empty lines dropped. */
const toLines = (text: string): string[] => splitValues(text.replace(/,/g, '\n'));

/** The members of a claim path, one per line (a member may hold dots and commas: CircleCI's claims do). */
const toPath = (text: string): string[] =>
  text
    .split('\n')
    .map((v) => v.trim())
    .filter((v) => v !== '');

/** A text the API takes as null when it is empty: the field holds "" for null. */
function nullableText(signal: { (): string; set(v: string): void }, options: { open?: () => void } = {}): FillField {
  return {
    read: () => signal().trim() || null,
    write: (v) => {
      if (v !== null && typeof v !== 'string') return 'a text, or null for none';
      options.open?.();
      signal.set(v ?? '');
      return null;
    },
  };
}

/** The CI systems offered first (R-UI-035): the named kinds, then every other system as a generic issuer with a recipe. */
const KINDS: readonly CiIssuerKind[] = ['gitlab', 'github', 'bitbucket', 'generic'];

/**
 * The settings of a CI issuer (R-UI-035, R-CI-001, R-CI-002): the create form (with the discovery and
 * key check of `validate`) and the editor of an issuer that API created. An issuer declared in the
 * Helm configuration is shown read-only under the mark **Helm configuration** with its help (Q-CI-16); so is
 * every issuer for a caller without `ci:write`. The save sends the full representation with the loaded
 * `ETag`; a 412 opens the conflict dialog. The 422 codes of the validation show next to the field they
 * name and as the notice of the form.
 */
/** The issuer's fields by the labels of its read-only view, for the conflict dialog (R-UI-042, Q-UI-1210). */
function issuerConflictFields(): Record<string, string> {
  return {
    '/name': $localize`:@@ci.form.name:Name`,
    '/issuer': $localize`:@@ci.form.issuer:Issuer URL`,
    '/description': $localize`:@@ci.form.description:Description`,
    '/enabled': $localize`:@@ci.form.enabled:Enabled`,
    '/availableToProjects': $localize`:@@ci.form.available:Available to projects`,
    '/allowedAudiences': $localize`:@@ci.form.audiences:Accepted audiences`,
    '/exclusiveAudience': $localize`:@@ci.form.exclusive:Only these audiences`,
    '/allowedAlgorithms': $localize`:@@ci.form.algorithms:Signing algorithms`,
    '/publicIssuer': $localize`:@@ci.form.public:Public issuer`,
    '/pinClaims': $localize`:@@ci.form.pin-claims:Pin claims`,
    '/requiredClaims': $localize`:@@ci.form.required-claims:Required claims`,
    '/clockSkewSeconds': $localize`:@@ci.form.skew:Clock skew (seconds)`,
    '/maxTtlSeconds': $localize`:@@ci.form.max-ttl:Maximum token lifetime (seconds)`,
    '/discoveryUrl': $localize`:@@ci.form.discovery:Discovery document`,
    '/jwksUri': $localize`:@@ci.form.jwks:Key set URL`,
    '/caBundleRef': $localize`:@@ci.form.ca:CA bundle`,
    '/useOutboundProxy': $localize`:@@ci.form.proxy:Outbound proxy`,
    '/browseProvider': $localize`:@@ci.form.browse:Pipeline picker`,
    '/singleUseSubjectTokens': $localize`:@@ci.form.single-use:Reject a second exchange of the same ID token`,
    '/toleratedAudiences': $localize`:@@ci.form.tolerated:Audiences beside this server's`,
    '/protectionClaim': $localize`:@@ci.form.protection-claim:Claim of a protected branch`,
    '/repositoryClaim': $localize`:@@ci.form.repository-claim:Claim of the repository ID`,
    '/refClaim': $localize`:@@ci.form.ref-claim:Claim of the branch`,
    '/environmentClaim': $localize`:@@ci.form.environment-claim:Claim of the environment`,
  };
}

/**
 * The audiences the server takes for an issuer whose request names none (`defaultAudiences` of the CI issuers, R-CI-002): the base URL
 * and `npm:<host>`, the audience pnpm asks for (formats/npm.md). The host is the base URL's, without the brackets of an IPv6 address.
 */
export function audiencesOf(base: string): readonly string[] {
  try {
    return [base, `npm:${new URL(base).hostname.replace(/^\[(.*)\]$/, '$1')}`];
  } catch {
    return [base];
  }
}

@Component({
  selector: 'quader-ci-issuer-form',
  imports: [AgentMark, Busy, Checkbox, ConnectionTest, ErrorNotice, Disclosure, Help, SelectField, SettlesOnEdit, TextField],
  template: `
    @if (configured()) {
      <!-- An issuer of the Helm configuration (Q-CI-16): a lock and two words, what they mean behind the sign, as a declared Bastion's
           (Q-UI-1629); its fields stay read-only fields, and Delete says why it cannot act (R-UI-270). -->
      <p class="source" data-testid="ci-issuer-declared">
        <span class="material-icons inline" aria-hidden="true">lock</span><span class="help-anchor">{{ helmName }}</span
        ><quader-help [text]="declaredHelp" [about]="helmName" />
      </p>
      @if (issuer()?.removedFromConfiguration) {
        <p class="source-note warn" role="note">
          <span class="material-icons" aria-hidden="true">warning</span>
          <span i18n="@@ci.form.removed">
            The issuer is no longer in the Helm configuration. It is disabled and kept, so its mappings and issued tokens stay; you can delete it now.
          </span>
        </p>
      }
    }

    @if (readonly()) {
      @if (issuer(); as i) {
        <div class="readonly-fields">
          <quader-text-field width="name" i18n-label="@@ci.form.name" label="Name" name="ro-name" [value]="i.name" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.system" label="CI system" name="ro-kind" [value]="systemName()" [readonly]="true" />
          <quader-text-field width="full" i18n-label="@@ci.form.issuer" label="Issuer URL" name="ro-issuer" [value]="i.issuer" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.description" label="Description" name="ro-description" [value]="i.description || '–'" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.enabled" label="Enabled" name="ro-enabled" [value]="i.enabled ? yes : no" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.available" label="Available to projects" name="ro-available" [value]="i.availableToProjects ? yes : no" [readonly]="true" [help]="availableHelp" />
          <quader-text-field width="full" i18n-label="@@ci.form.audiences" label="Accepted audiences" name="ro-audiences" [value]="i.allowedAudiences.join(', ')" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.exclusive" label="Only these audiences" name="ro-exclusive" [value]="i.exclusiveAudience ? yes : no" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.algorithms" label="Signing algorithms" name="ro-algorithms" [value]="i.allowedAlgorithms.join(', ')" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.public" label="Public issuer" name="ro-public" [value]="i.publicIssuer ? yes : no" [readonly]="true" />
          <quader-text-field width="full" i18n-label="@@ci.form.pin-claims" label="Pin claims" name="ro-pinClaims" [value]="i.pinClaims.join(', ')" [readonly]="true" />
          <quader-text-field width="full" i18n-label="@@ci.form.required-claims" label="Required claims" name="ro-requiredClaims" [value]="i.requiredClaims.join(', ')" [readonly]="true" />
          <quader-text-field width="duration" i18n-label="@@ci.form.skew" label="Clock skew (seconds)" name="ro-skew" [value]="'' + i.clockSkewSeconds" [readonly]="true" />
          <quader-text-field width="duration" i18n-label="@@ci.form.max-ttl" label="Maximum token lifetime (seconds)" name="ro-maxTtl" [value]="i.maxTtlSeconds === null || i.maxTtlSeconds === undefined ? '–' : '' + i.maxTtlSeconds" [readonly]="true" />
          <quader-text-field width="full" i18n-label="@@ci.form.discovery" label="Discovery document" name="ro-discovery" [value]="i.discoveryUrl ?? '–'" [readonly]="true" />
          <quader-text-field width="full" i18n-label="@@ci.form.jwks" label="Key set URL" name="ro-jwks" [value]="i.jwksUri ?? '–'" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.ca" label="CA bundle" name="ro-ca" [value]="i.caBundleRef ?? '–'" [readonly]="true" />
          <quader-text-field width="full" i18n-label="@@ci.form.proxy" label="Outbound proxy" name="ro-proxy" [value]="i.useOutboundProxy ? yes : no" [readonly]="true" />
          <quader-text-field width="name" i18n-label="@@ci.form.browse" label="Pipeline picker" name="ro-browse" [value]="i.browseProvider ?? '–'" [readonly]="true" [help]="browseHelp" />
          @if (i.toleratedAudiences.length > 0) {
            <quader-text-field width="full" i18n-label="@@ci.form.tolerated" label="Audiences beside this server's" name="ro-tolerated" [value]="i.toleratedAudiences.join(', ')" [readonly]="true" />
          }
          @if (i.kind === 'generic') {
            <quader-text-field width="name" i18n-label="@@ci.form.protection-claim" label="Claim of a protected branch" name="ro-protection" [value]="pathText(i.protectionClaim)" [readonly]="true" />
            <quader-text-field width="name" i18n-label="@@ci.form.repository-claim" label="Claim of the repository ID" name="ro-repository" [value]="pathText(i.repositoryClaim)" [readonly]="true" />
            <quader-text-field width="name" i18n-label="@@ci.form.ref-claim" label="Claim of the branch" name="ro-ref" [value]="pathText(i.refClaim)" [readonly]="true" />
            <quader-text-field width="name" i18n-label="@@ci.form.environment-claim" label="Claim of the environment" name="ro-environment" [value]="pathText(i.environmentClaim)" [readonly]="true" />
          }
        </div>
      }
    } @else {
      @if (error(); as e) {
        <quader-error-notice [error]="e" />
      }
      <form data-agent-form="createCiIssuer replaceCiIssuer" class="form-grid" (submit)="submit($event)" novalidate [quaderSettles]="error()">
        @if (isNew()) {
          <div class="field" role="group" aria-labelledby="ci-form-system-label">
            <span id="ci-form-system-label" class="field-label" i18n="@@ci.form.system">CI system</span>
            <div class="presets">
              @for (k of kinds; track k) {
                <button class="btn btn-default preset" type="button" [attr.aria-pressed]="kind() === k" (click)="chooseKind(k)" [attr.data-testid]="'ci-kind-' + k">
                  {{ kindName(k) }}
                </button>
              }
            </div>
            <quader-agent-mark [on]="marks.has('kind')" />
          </div>
          @if (kind() === 'generic') {
            <quader-select-field
              i18n-label="@@ci.form.recipe"
              label="Which CI system"
              name="recipe"
              width="full"
              [options]="recipeOptions()"
              [value]="recipe()"
              (valueChange)="chooseRecipe($event)"
              [loading]="profilesLoading() ? loadingProfiles : null"
              [refusal]="error()" pointer="/recipe"
            />
            <quader-agent-mark [on]="marks.has('recipe')" />
          }
          @if (hosts().length > 1) {
            <div class="field" role="group" aria-labelledby="ci-form-host-label">
              <span id="ci-form-host-label" class="field-label" i18n="@@ci.form.host">Where it runs</span>
              <div class="presets">
                @for (h of hosts(); track h.id) {
                  <button class="btn btn-default preset" type="button" [attr.aria-pressed]="host() === h.id" (click)="chooseHost(h.id)">
                    {{ hostName(h.id) }}
                  </button>
                }
              </div>
            </div>
          }
          @if (hostParam(); as param) {
            <quader-text-field
              [width]="param === 'host' || param === 'tenant' || param === 'organization' ? 'name' : 'bytes'"
              [label]="paramName(param)"
              name="hostValue"
              [value]="hostValue()"
              (valueChange)="setHostValue($event)"
              [required]="true"
            />
          }
          <quader-text-field
            width="name"
            i18n-label="@@ci.form.name"
            label="Name"
            name="name"
            [(value)]="name"
            [required]="true"
            [error]="nameProblem()" [refusal]="error()" pointer="/name"
            i18n-hint="@@ci.form.name-hint"
            hint="Lower-case letters, digits, dot, underscore and hyphen. It cannot be changed later."
          />
          <quader-agent-mark [on]="marks.has('name')" />
        }
        <quader-text-field
          width="full"
          i18n-label="@@ci.form.issuer"
          label="Issuer URL"
          name="issuer"
          type="text"
          [(value)]="url"
          [required]="true"
          [readonly]="!isNew()"
          [error]="urlProblem()" [refusal]="error()" pointer="/issuer"
          i18n-hint="@@ci.form.issuer-hint-any"
          hint="The iss of the CI system's ID tokens, https only, compared exactly."
        />
        <quader-agent-mark [on]="marks.has('issuer')" />
        @if (isNew() || !readonly()) {
          <div class="test-row">
            <button class="btn btn-default" type="button" [disabled]="testing()" [quaderBusy]="testing()" (click)="testConnection()" data-testid="ci-test-connection" i18n="@@ci.form.test">Test connection</button>
          </div>
          @if (testError(); as e) {
            <quader-error-notice [error]="e" />
          }
          @if (testing() || testRun().stages.length > 0) {
            <quader-connection-test class="test-result" data-testid="ci-test-result" [run]="testRun()" [running]="testing()" [at]="testedAt()" />
          }
        }
        <quader-text-field width="name" i18n-label="@@ci.form.description" label="Description" name="description" [(value)]="description" [refusal]="error()" pointer="/description" />
        <quader-agent-mark [on]="marks.has('description')" />
        <quader-checkbox [checked]="enabled()" (checkedChange)="enabled.set($event)" i18n="@@ci.form.enabled-check">Enabled (disabling revokes the tokens issued through this issuer)</quader-checkbox>
        <quader-agent-mark [on]="marks.has('enabled')" />
        <!-- The administrator's approval for projects (R-CI-035): a main setting, never behind the disclosure. -->
        <quader-checkbox [checked]="availableToProjects()" [help]="availableHelp" [about]="availableName" (checkedChange)="availableToProjects.set($event)">
          <ng-container i18n="@@ci.form.available-check">Available to projects: their Owners may give its pipelines rights</ng-container>
        </quader-checkbox>
        <quader-agent-mark [on]="marks.has('availableToProjects')" />
        @if (isNew() && !audienceRequired()) {
          @if (addressFailure(); as f) {
            <!-- The default of the field below is made of this server's address: a failed read of it is said where the default is missing. -->
            <quader-error-notice data-testid="ci-address-failure" [error]="f" [text]="addressUnread" (retry)="addressFailure.retry()" />
          }
        }
        <quader-text-field
          width="full"
          i18n-label="@@ci.form.audiences-lines"
          label="Accepted audiences"
          name="audiences"
          type="textarea" [grow]="true"
          [(value)]="audiences"
          [required]="audienceRequired()"
          [refusal]="error()" pointer="/allowedAudiences"
          [hint]="audienceRequired() ? audiencesRequiredHint : audiencesHint()"
        />
        <quader-agent-mark [on]="marks.has('allowedAudiences')" />
        <quader-checkbox data-pointer="/publicIssuer" [checked]="publicIssuer()" [help]="publicHelp" [about]="publicName" (checkedChange)="publicIssuer.set($event)">
          <ng-container i18n="@@ci.form.public-check-any">Public issuer: every mapping must pin an ID of a repository or a group</ng-container>
        </quader-checkbox>
        @if (fieldError('/publicIssuer'); as text) {
          <p class="field-error">{{ text }}</p>
        }
        <quader-agent-mark [on]="marks.has('publicIssuer')" />
        <quader-text-field
          width="full"
          i18n-label="@@ci.form.pin-lines"
          label="Pin claims"
          name="pinClaims"
          type="textarea" [grow]="true"
          [(value)]="pinClaims"
          [refusal]="error()" pointer="/pinClaims"
          i18n-hint="@@ci.form.pin-hint-any"
          hint="One per line. Immutable ID claims only."
        />
        <quader-agent-mark [on]="marks.has('pinClaims')" />

        @if (browseKind() && connectionsFailure(); as f) {
          <!-- Above the closed fold: a failed read of the connections takes the default of the Pipeline picker inside it away. -->
          <quader-error-notice data-testid="ci-connections-failure" [error]="f" [text]="connectionsUnread" (retry)="connectionsFailure.retry()" />
        }
        <quader-disclosure
          i18n-heading="@@ci.form.advanced"
          heading="More settings"
          i18n-hint="@@ci.form.advanced-hint"
          hint="Discovery, algorithms, claims, lifetimes and the connection to the issuer."
          [(expanded)]="moreOpen"
        >
          <quader-agent-mark [on]="marks.any(...advancedMembers)" [fields]="advancedMarked()" />
          <quader-text-field width="full" i18n-label="@@ci.form.discovery" label="Discovery document" name="discoveryUrl" [(value)]="discoveryUrl" [refusal]="error()" pointer="/discoveryUrl" i18n-hint="@@ci.form.discovery-hint" hint="Empty: the issuer URL followed by /.well-known/openid-configuration" />
          <quader-text-field width="full" i18n-label="@@ci.form.jwks" label="Key set URL" name="jwksUri" [(value)]="jwksUri" [refusal]="error()" pointer="/jwksUri" i18n-hint="@@ci.form.jwks-hint" hint="Empty: the jwks_uri of the discovery document" />
          <fieldset class="algorithms" data-pointer="/allowedAlgorithms">
            <legend class="field-label" i18n="@@ci.form.algorithms">Signing algorithms</legend>
            @for (a of algorithms; track a) {
              <quader-checkbox [checked]="algorithmSet().includes(a)" (checkedChange)="toggleAlgorithm(a, $event)">{{ a }}</quader-checkbox>
            }
            @if (fieldError('/allowedAlgorithms'); as text) {
              <p class="field-error">{{ text }}</p>
            }
          </fieldset>
          <quader-checkbox [checked]="exclusiveAudience()" (checkedChange)="exclusiveAudience.set($event)" i18n="@@ci.form.exclusive-check">Accept only tokens whose audience is in the list above</quader-checkbox>
          <quader-text-field width="full" i18n-label="@@ci.form.tolerated-lines" label="Audiences beside this server's" name="toleratedAudiences" type="textarea" [grow]="true" [(value)]="tolerated" [refusal]="error()" pointer="/toleratedAudiences" i18n-hint="@@ci.form.tolerated-hint" hint="One pattern per line. A token may name them beside this server's audience, never alone." />
          <quader-text-field width="full" i18n-label="@@ci.form.required-lines" label="Required claims" name="requiredClaims" type="textarea" [grow]="true" [(value)]="requiredClaims" [refusal]="error()" pointer="/requiredClaims" i18n-hint="@@ci.form.required-hint-lines" hint="One per line." />
          @if (kind() === 'generic') {
            <quader-text-field width="name" i18n-label="@@ci.form.protection-claim" label="Claim of a protected branch" name="protectionClaim" type="textarea" [grow]="true" [minRows]="1" [(value)]="protectionClaim" [refusal]="error()" pointer="/protectionClaim" [hint]="pathHint" />
            <quader-text-field width="name" i18n-label="@@ci.form.repository-claim" label="Claim of the repository ID" name="repositoryClaim" type="textarea" [grow]="true" [minRows]="1" [(value)]="repositoryClaim" [refusal]="error()" pointer="/repositoryClaim" [hint]="pathHint" />
            <quader-text-field width="name" i18n-label="@@ci.form.ref-claim" label="Claim of the branch" name="refClaim" type="textarea" [grow]="true" [minRows]="1" [(value)]="refClaim" [refusal]="error()" pointer="/refClaim" [hint]="pathHint" />
            <quader-text-field width="name" i18n-label="@@ci.form.environment-claim" label="Claim of the environment" name="environmentClaim" type="textarea" [grow]="true" [minRows]="1" [(value)]="environmentClaim" [refusal]="error()" pointer="/environmentClaim" [hint]="pathHint" />
          }
          <quader-text-field width="duration" i18n-label="@@ci.form.skew" label="Clock skew (seconds)" name="clockSkewSeconds" type="number" [(value)]="clockSkew" [refusal]="error()" pointer="/clockSkewSeconds" i18n-hint="@@ci.form.skew-hint" hint="0 to 300" />
          <quader-text-field width="duration" i18n-label="@@ci.form.max-ttl" label="Maximum token lifetime (seconds)" name="maxTtlSeconds" type="number" [(value)]="maxTtl" [refusal]="error()" pointer="/maxTtlSeconds" i18n-hint="@@ci.form.max-ttl-hint" hint="Empty: only the global maximum applies" />
          <quader-checkbox [checked]="singleUse()" (checkedChange)="singleUse.set($event)" i18n="@@ci.form.single-use">Reject a second exchange of the same ID token</quader-checkbox>
          <quader-checkbox [checked]="useOutboundProxy()" (checkedChange)="useOutboundProxy.set($event)" i18n="@@ci.form.proxy-check">Fetch discovery and keys through the outbound proxy</quader-checkbox>
          <quader-text-field width="name" i18n-label="@@ci.form.ca" label="CA bundle" name="caBundleRef" [(value)]="caBundleRef" [refusal]="error()" pointer="/caBundleRef" i18n-hint="@@ci.form.ca-hint" hint="A reference such as file:/path or env:NAME, for an instance behind a private CA" />
          @if (browseKind()) {
            <quader-select-field
              i18n-label="@@ci.form.browse"
              label="Pipeline picker"
              name="browseProvider"
              [options]="browseOptions()"
              [value]="browseProvider()"
              (valueChange)="chooseBrowse($event)"
              [refusal]="error()" pointer="/browseProvider"
              [help]="browseHelp"
            />
          }
        </quader-disclosure>

        @if (isNew()) {
          <quader-checkbox [checked]="validate()" (checkedChange)="validate.set($event)" i18n="@@ci.form.validate">Check the discovery document and the keys before saving</quader-checkbox>
          <quader-agent-mark [on]="marks.has('validate')" />
        }
        <div class="row-actions">
          <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()">
            @if (isNew()) {
              <ng-container i18n="@@ci.form.create">Create issuer</ng-container>
            } @else {
              <ng-container i18n="@@ci.form.save-changes">Save changes</ng-container>
            }
          </button>
        </div>
      </form>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .source {
      margin-block: var(--quader-space-2);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .source > .material-icons {
      margin-inline-end: var(--quader-space-1);
    }
    .source-note {
      display: flex;
      gap: var(--quader-space-2);
      align-items: flex-start;
      margin-block: var(--quader-space-2);
      color: var(--quader-text-muted);
    }
    .source-note.warn .material-icons {
      color: var(--quader-status-warn);
    }
    /*
     * A check box, or a group of them, keeps the measure of a text field (its margin below) before the next field; two check boxes
     * in a row keep a small one. The boxes inside a group are laid out by the group.
     */
    quader-checkbox,
    .algorithms {
      margin-block-end: var(--quader-space-3);
    }
    /* A refused save's notice keeps the same room before the form's first field. */
    quader-error-notice {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
    quader-checkbox:has(+ quader-checkbox) {
      margin-block-end: var(--quader-space-1);
    }
    .algorithms quader-checkbox {
      margin-block-end: 0;
    }
    .algorithms {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1) var(--quader-space-3);
      margin-block-start: 0;
      border: 0;
      padding: 0;
    }
    .algorithms legend {
      margin-block-end: var(--quader-space-1);
    }
    .presets {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .preset[aria-pressed='true'] {
      background: var(--quader-accent-container);
      color: var(--quader-on-accent-container);
      border-color: var(--quader-accent);
      font-weight: 600;
    }
    .test-row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-3);
    }
  `,
})
export class IssuerForm {
  /** The issuer to edit; null creates a new one. */
  readonly issuer = input<CiIssuer | null>(null);
  /** The `ETag` the issuer was loaded with. */
  readonly etag = input('');
  readonly saved = output<Versioned<CiIssuer>>();

  private readonly api = inject(CiApi);
  private readonly accounts = inject(CiAccountsApi);
  private readonly conflicts = inject(ConflictResolver);
  private readonly drafts = inject(DraftStore);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly address = inject(ServerAddress);

  protected readonly algorithms = ALGORITHMS;
  protected readonly helmName = $localize`:@@ci.form.source.helm:Helm configuration`;
  protected readonly declaredHelp = $localize`:@@ci.form.source.helm-help:Its settings are set in config.ci.issuers of the Helm configuration and changed there. Its mappings are managed here.`;
  protected readonly publicName = $localize`:@@ci.form.public:Public issuer`;
  // The criterion is who can create groups and projects, not who can sign up (R-CI-005, H-30): off, a read-only mapping may match
  // by path alone, and a path freed by a rename or deletion can be taken by anyone who may create a group or project there.
  protected readonly publicHelp = $localize`:@@ci.form.public-help-own:On for a CI anyone can use, such as gitlab.com or github.com: its jobs read only what is public and what their mappings grant. Off only for your organization's own CI, such as an internal GitLab: its jobs also read what is internal, and a read-only mapping may match by path alone, so it also grants to a repository that takes over a freed path. Switching it on ends the tokens the issuer gave.`;
  protected readonly pathHint = $localize`:@@ci.form.path-hint:One member of the claim path per line; one line for a top-level claim. Empty: the CI system has no such claim.`;
  protected readonly loadingProfiles = $localize`:@@ci.form.profiles-loading:Loading the CI systems…`;
  protected readonly kinds = KINDS;
  protected readonly availableName = $localize`:@@ci.form.available:Available to projects`;
  protected readonly availableHelp = $localize`:@@ci.form.available-help:On, the Owners of every project can choose this issuer for the mappings of their project. Off, no project is offered it: the mappings projects already have on it are kept but give nothing, and the tokens they gave end at once.`;
  protected readonly yes = $localize`:@@ci.yes:yes`;
  protected readonly no = $localize`:@@ci.no:no`;

  protected readonly name = signal('');
  protected readonly url = signal('https://');
  protected readonly description = signal('');
  protected readonly enabled = signal(true);
  protected readonly availableToProjects = signal(false);
  protected readonly audiences = signal('');
  protected readonly exclusiveAudience = signal(true);
  protected readonly publicIssuer = signal(true);
  protected readonly pinClaims = signal('');
  protected readonly requiredClaims = signal('');
  protected readonly algorithmSet = signal<readonly string[]>(['RS256']);
  protected readonly discoveryUrl = signal('');
  protected readonly jwksUri = signal('');
  protected readonly clockSkew = signal('60');
  protected readonly maxTtl = signal('');
  protected readonly singleUse = signal(false);
  protected readonly useOutboundProxy = signal(false);
  protected readonly caBundleRef = signal('');
  /** The provider connection of the mapping editor's picker (R-CI-038): "" for none. */
  protected readonly browseProvider = signal('');
  /** A choice of the administrator stands; until then the field follows the default of the host. */
  private browseTouched = false;
  /** The connections the picker can browse with (ci:read); without them the field offers none but the stored one. */
  private readonly connectionReads = resource({ loader: () => this.accounts.providers() });
  private readonly connections = computed<readonly CiProvider[]>(() => valueOf(this.connectionReads) ?? []);
  /** The failed read of the connections, kept while it reads again, and its Retry (R-UI-216). */
  protected readonly connectionsFailure = failureOf(this.connectionReads);
  protected readonly connectionsUnread = $localize`:@@ci.form.connections-unread:The provider connections could not be read, so the Pipeline picker under More settings cannot offer them.`;
  protected readonly browseHelp = $localize`:@@ci.form.browse-help:The provider connection the mapping editor searches with for repositories and branches, so that nobody types their IDs. The default is the connection on the host that runs this CI system.`;
  /** The kind of connection the issuer's CI system is browsed with (Q-CI-81); none for a CI system without a picker. */
  protected readonly browseKind = computed(() => {
    switch (this.kind()) {
      case 'github':
      case 'gitlab':
      case 'bitbucket':
        return this.kind();
      case 'generic':
        return this.recipe() === 'forgejo' ? 'forgejo' : null;
    }
    return null;
  });
  protected readonly browseOptions = computed<readonly SelectOption[]>(() => [
    // The stored connection keeps its name in the field while the connections cannot be read.
    ...(this.connectionsFailure() && this.browseProvider() !== '' ? [{ value: this.browseProvider(), label: this.browseProvider() }] : []),
    ...this.connections()
      .filter((c) => c.kind === this.browseKind())
      // The address only where it says what the kind does not: a self-hosted instance (the owner on CI P4's preview, 2026-12-04).
      .map((c) => {
        const host = providerHost(c.webUrl);
        return { value: c.name, label: ['github.com', 'gitlab.com', 'bitbucket.org'].includes(host) ? c.name : `${c.name} · ${host}` };
      }),
    { value: '', label: $localize`:@@ci.form.browse-none:None: the condition is typed by hand` },
  ]);
  protected readonly validate = signal(true);
  protected readonly kind = signal<CiIssuerKind>('gitlab');
  protected readonly recipe = signal('');
  protected readonly host = signal('');
  protected readonly hostValue = signal('');
  protected readonly tolerated = signal('');
  protected readonly protectionClaim = signal('');
  protected readonly repositoryClaim = signal('');
  protected readonly refClaim = signal('');
  protected readonly environmentClaim = signal('');
  /** The CI system the new issuer is for, to the page's title (R-UI-035: "New GitHub issuer"). */
  readonly kindChange = output<CiIssuerKind>();

  protected readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly profilesLoading = signal(true);
  protected readonly profile = computed(() => profileOf(this.profiles(), this.kind(), this.recipe()));
  protected readonly hosts = computed(() => this.profile()?.hosts ?? []);
  /** The system's tokens never name this server's URL (R-CI-034): the field has no default and must be filled. */
  protected readonly audienceRequired = computed(() => this.profile()?.audienceRequired === true);
  private readonly baseUrl = resource({ loader: () => this.address.baseUrl() });
  /** The failed read of the server's address, kept while it reads again, and its Retry (R-UI-216). */
  protected readonly addressFailure = failureOf(this.baseUrl);
  protected readonly addressUnread = $localize`:@@ci.form.address-unread:This server's address could not be read, so the audiences are not filled in.`;
  /**
   * The audiences the server fills in for a new issuer whose request names none (R-CI-002): this server's base URL and `npm:<host>`,
   * one per line; `null` while the base URL is not read, `''` where the server has none, `undefined` when its read failed.
   */
  private readonly defaultAudiences = computed((): string | null | undefined => {
    if (this.addressFailure()) return undefined;
    const base = valueOf(this.baseUrl);
    if (base === undefined) return null;
    return base ? audiencesOf(base).join('\n') : '';
  });
  /** What the field was last filled with by default; the field follows the default only while it holds that or nothing. */
  private audiencesFilled = '';
  protected readonly audiencesHint = computed(() => {
    switch (this.defaultAudiences()) {
      case '':
        return $localize`:@@ci.form.audiences-hint-no-base:One per line. This server has no base URL, so name the audiences.`;
      case undefined:
        return $localize`:@@ci.form.audiences-hint:One per line. Empty: the base URL of this server and npm:host.`;
      default:
        return $localize`:@@ci.form.audiences-hint-lines:One per line.`;
    }
  });
  protected readonly audiencesRequiredHint = $localize`:@@ci.form.audiences-required-hint:One per line. For Entra, the client ID of Quader's app registration; its tokens never name this server's address.`;
  protected readonly hostParam = computed(() => this.hosts().find((h) => h.id === this.host())?.param ?? null);
  protected readonly recipeOptions = computed<readonly SelectOption[]>(() => [
    ...this.profiles()
      .filter((p) => p.kind === 'generic')
      .map((p) => ({ value: p.id, label: ciRecipeLabel(p.id, p.title) })),
    { value: '', label: $localize`:@@ci.form.recipe-other:Another system: name its claims yourself` },
  ]);
  protected readonly testing = signal(false);
  /** The connection test as it runs (R-UI-288): its stages arrive one by one. */
  protected readonly testRun = signal<ConnectionTestRun>(NO_RUN);
  protected readonly testedAt = signal(new Date());
  private testAbort: AbortController | null = null;
  protected readonly testError = signal<ApiError | null>(null);

  protected readonly busy = signal(false);
  protected readonly attempted = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  /** **More settings**, opened where the assistant set one of its fields (R-AGENT-014). */
  protected readonly moreOpen = signal(false);
  /** Opens **More settings** before a field behind it is set. */
  private readonly advanced = { open: () => this.moreOpen.set(true) };
  /** The members behind **More settings**, whose marks stand as one line at its top. */
  protected readonly advancedMembers = [
    'discoveryUrl',
    'jwksUri',
    'allowedAlgorithms',
    'exclusiveAudience',
    'toleratedAudiences',
    'requiredClaims',
    'protectionClaim',
    'repositoryClaim',
    'refClaim',
    'environmentClaim',
    'clockSkewSeconds',
    'maxTtlSeconds',
    'singleUseSubjectTokens',
    'useOutboundProxy',
    'caBundleRef',
    'browseProvider',
  ];
  protected readonly advancedMarked = computed(() => {
    const labels = issuerConflictFields();
    return this.advancedMembers
      .filter((m) => this.marks.has(m))
      .map((m) => labels[`/${m}`] ?? m)
      .join(', ');
  });
  protected readonly isNew = computed(() => this.issuer() === null);
  protected readonly configured = computed(() => this.issuer()?.source === 'configuration');
  protected readonly readonly = computed(() => !this.isNew() && (this.configured() || !this.session.has('ci:write')));

  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014), registered once the input tells a new issuer from a stored one: the CI system first,
   * whose defaults fill the fields as its buttons do, then each member as the API names it; a field behind **More settings** opens it.
   * The name, kind, URL and recipe of a stored issuer are fixed. A read-only issuer takes none, and the person saves.
   */
  protected readonly marks = agentFill(
    () => (this.isNew() ? 'createCiIssuer' : 'replaceCiIssuer'),
    {
      kind: this.newOnly('kind', {
        read: () => this.kind(),
        write: (v) => {
          if (!KINDS.includes(v as CiIssuerKind)) return `one of ${KINDS.join(', ')}`;
          if (v !== this.kind()) this.chooseKind(v as CiIssuerKind);
          return null;
        },
      }),
      recipe: this.newOnly(
        'recipe',
        this.generic({
          read: () => this.recipe(),
          write: (v) => {
            const ids = this.recipeOptions().map((o) => o.value);
            if (typeof v !== 'string' || !ids.includes(v)) return `one of the recipes ${ids.filter((id) => id !== '').join(', ')}, or "" for another system`;
            this.chooseRecipe(v);
            return null;
          },
        }),
      ),
      name: this.newOnly('name', text(this.name, { max: 64 })),
      issuer: this.newOnly('issuer', text(this.url, { max: 2048 })),
      description: text(this.description, { max: 1024 }),
      enabled: flag(this.enabled),
      availableToProjects: flag(this.availableToProjects),
      allowedAudiences: this.lines(this.audiences),
      publicIssuer: flag(this.publicIssuer),
      pinClaims: this.lines(this.pinClaims),
      discoveryUrl: nullableText(this.discoveryUrl, this.advanced),
      jwksUri: nullableText(this.jwksUri, this.advanced),
      allowedAlgorithms: {
        read: () => this.algorithmSet(),
        write: (v) => {
          if (!Array.isArray(v) || v.length === 0 || !v.every((a) => (ALGORITHMS as readonly unknown[]).includes(a))) return `a list of ${ALGORITHMS.join(', ')}`;
          this.moreOpen.set(true);
          this.algorithmSet.set(ALGORITHMS.filter((a) => (v as unknown[]).includes(a)));
          return null;
        },
      },
      exclusiveAudience: flag(this.exclusiveAudience, this.advanced),
      toleratedAudiences: this.lines(this.tolerated, this.advanced.open),
      requiredClaims: this.lines(this.requiredClaims, this.advanced.open),
      protectionClaim: this.generic(this.path(this.protectionClaim)),
      repositoryClaim: this.generic(this.path(this.repositoryClaim)),
      refClaim: this.generic(this.path(this.refClaim)),
      environmentClaim: this.generic(this.path(this.environmentClaim)),
      clockSkewSeconds: whole(this.clockSkew, 0, 300, this.advanced),
      maxTtlSeconds: {
        read: () => (/^\d+$/.test(this.maxTtl().trim()) ? Number(this.maxTtl().trim()) : null),
        write: (v) => {
          if (v !== null && (typeof v !== 'number' || !Number.isInteger(v) || v < 1)) return 'a whole number of seconds from 1, or null for the global maximum alone';
          this.moreOpen.set(true);
          this.maxTtl.set(v === null ? '' : String(v));
          return null;
        },
      },
      singleUseSubjectTokens: flag(this.singleUse, this.advanced),
      useOutboundProxy: flag(this.useOutboundProxy, this.advanced),
      caBundleRef: nullableText(this.caBundleRef, this.advanced),
      browseProvider: {
        read: () => this.browseProvider(),
        write: (v) => {
          const names = this.browseOptions().map((o) => o.value);
          if (!this.browseKind()) return 'no value: this CI system has no pipeline picker';
          if (typeof v !== 'string' || !names.includes(v)) return `one of the connections ${names.filter((n) => n !== '').join(', ')}, or "" for none`;
          this.moreOpen.set(true);
          this.chooseBrowse(v);
          return null;
        },
      },
      validate: unless(() => (this.isNew() ? null : 'The issuer has no field for validate.'), flag(this.validate)),
    },
    {
      values: () => (this.isNew() ? { ...this.body(), validate: this.validate() } : this.body()),
      closed: () => (this.readonly() ? 'The issuer is read-only here: it is declared in the Helm configuration, or the user lacks ci:write.' : null),
      missing: (member) =>
        member === 'allowedTyp' || member === 'allowMissingTyp' ? 'The form keeps the typ the issuer has; the API sets it.' : `The issuer has no field for ${member}.`,
    },
  );

  protected readonly nameProblem = computed(() =>
    this.attempted() && !CI_NAME_PATTERN.test(this.name().trim())
      ? $localize`:@@ci.form.name-invalid:Use two to 64\u00a0characters: lower-case letters, digits, dot, underscore or hyphen, starting with a letter or digit.`
      : null,
  );
  protected readonly urlProblem = computed(() =>
    this.attempted() && !/^https:\/\/[^/\s]+/.test(this.url().trim())
      ? $localize`:@@ci.form.url-invalid:The issuer URL must be an https URL.`
      : null,
  );

  /** True when the form holds entries that are not stored yet. */
  private dirty(): boolean {
    if (this.readonly()) return false;
    const stored = this.issuer();
    if (stored === null) return this.name() !== '' || this.description() !== '' || this.url() !== 'https://';
    return Object.keys(changedMembers(this.body(), stored)).length > 0;
  }

  /** The administrator's choice of the picker's connection; it stands from now on. */
  protected chooseBrowse(name: string): void {
    this.browseTouched = true;
    this.browseProvider.set(name);
  }

  /**
   * The default of the picker's connection, as the server takes it (R-CI-038): the connection of the issuer's kind whose web address is
   * on the host that runs the CI system: github.com for GitHub's own and an enterprise's issuer, the subdomain of GHE.com, the host
   * of a self-managed GitLab, GitHub Enterprise Server and Forgejo, bitbucket.org for every workspace.
   */
  private defaultBrowse(): string {
    const kind = this.browseKind();
    if (!kind) return '';
    let host = '';
    const value = this.hostValue().trim();
    switch (this.host()) {
      case 'github.com':
      case 'enterprise-cloud':
        host = 'github.com';
        break;
      case 'ghe.com':
        host = value ? `${value}.ghe.com` : '';
        break;
      case 'bitbucket.org':
      case 'gitlab.com':
      case 'codeberg.org':
        host = this.host();
        break;
      default:
        host = value;
    }
    const match = this.connections()
      .filter((c) => c.kind === kind && providerHost(c.webUrl).toLowerCase() === host.toLowerCase())
      .map((c) => c.name)
      .sort();
    return match[0] ?? '';
  }

  constructor() {
    // A new issuer's audiences are the server's default as values in the field (CLAUDE.md: a default is a value in the field, Q-UI-2138),
    // none for a CI system whose tokens never name this server (Entra); an entry of the administrator stands.
    effect(() => {
      const next = this.audienceRequired() ? '' : (this.defaultAudiences() ?? '');
      untracked(() => {
        const current = this.audiences();
        if (!this.isNew() || (current !== '' && current !== this.audiencesFilled)) return;
        this.audiences.set(next);
        this.audiencesFilled = next;
      });
    });
    // A new issuer's picker follows the host until the administrator chooses (R-UI-035: a default is a value in the field).
    effect(() => {
      const next = this.defaultBrowse();
      untracked(() => {
        if (!this.browseTouched && this.isNew()) this.browseProvider.set(next);
      });
    });
    // The entries of an open, changed form: kept across a re-authentication and offered as "Copy draft as JSON" (R-UI-042).
    const destroy = inject(DestroyRef);
    this.drafts.track(() => (this.dirty() ? { ...this.body(), validate: this.validate() } : null), destroy);
    // A test still running when the form goes is cancelled: its stream ends with the request.
    destroy.onDestroy(() => this.testAbort?.abort());
    effect(() => {
      const i = this.issuer();
      untracked(() => {
        if (i) this.load(i);
        this.restoreDraft();
      });
    });
    void this.api.profiles().then(
      (list) => {
        this.profiles.set(list);
        this.profilesLoading.set(false);
        if (this.isNew() && this.host() === '') untracked(() => this.preset());
      },
      () => this.profilesLoading.set(false),
    );
  }

  /** A field of a new issuer only: what a stored issuer has there is fixed. */
  private newOnly(member: string, field: FillField): FillField {
    return unless(() => (this.isNew() ? null : `The ${member} of a stored issuer is fixed.`), field);
  }

  /** A field of the generic kind only. */
  private generic(field: FillField): FillField {
    return { read: field.read, write: (v) => (this.kind() === 'generic' ? field.write(v) : 'no value unless the kind is generic') };
  }

  /** A list held as the lines of a text area. */
  private lines(signal: { (): string; set(v: string): void }, open?: () => void): FillField {
    return lineList(() => signal(), (t) => (open?.(), signal.set(t)), toLines);
  }

  /** A claim's path held as the lines of a text area behind **More settings**. */
  private path(signal: { (): string; set(v: string): void }): FillField {
    return lineList(() => signal(), (t) => (this.moreOpen.set(true), signal.set(t)), toPath);
  }

  protected kindName(k: string): string {
    return ciKindLabel(k);
  }
  protected hostName(id: string): string {
    return ciHostLabel(id);
  }
  protected paramName(param: string): string {
    return ciParamLabel(param);
  }
  /** The CI system of an issuer, as the read-only view names it: the kind, or the recipe of a generic issuer. */
  protected systemName(): string {
    const i = this.issuer();
    if (!i) return '';
    return i.kind === 'generic' ? ciRecipeLabel(i.recipe ?? '', this.profile()?.title ?? ciKindLabel('generic')) : ciKindLabel(i.kind);
  }
  protected pathText(p: readonly string[] | null | undefined): string {
    return p && p.length > 0 ? p.join(' › ') : '–';
  }

  protected chooseKind(k: CiIssuerKind): void {
    this.kind.set(k);
    this.recipe.set(k === 'generic' ? (this.profiles().find((p) => p.kind === 'generic')?.id ?? '') : '');
    this.kindChange.emit(k);
    this.preset();
  }

  protected chooseRecipe(id: string): void {
    this.recipe.set(id);
    this.preset();
  }

  protected chooseHost(id: string): void {
    this.host.set(id);
    this.hostValue.set('');
    this.fillUrl();
  }

  protected setHostValue(v: string): void {
    this.hostValue.set(v);
    this.fillUrl();
  }

  /** The issuer URL of the chosen host, with the value its template takes (R-UI-035: a one-click host). */
  private fillUrl(): void {
    const h = this.hosts().find((x) => x.id === this.host());
    if (!h) return;
    this.url.set(h.param ? h.template.replace(`{${h.param}}`, this.hostValue().trim()) : h.template);
    this.testAbort?.abort();
    this.testRun.set(NO_RUN);
    this.testError.set(null);
  }

  /**
   * The defaults of the chosen CI system as values in the fields (CLAUDE.md: a default is a value in the field): its pin and
   * required claims, its public flag, single use, the audiences it carries beside this server's and, for a generic issuer, the
   * claims of its roles; the first host.
   */
  private preset(): void {
    const p = this.profile();
    const roles = p?.roles ?? {};
    this.pinClaims.set((p?.pinClaims ?? []).join('\n'));
    this.requiredClaims.set((p?.requiredClaims ?? ['iss', 'aud', 'exp', 'sub']).join('\n'));
    this.publicIssuer.set(p?.publicIssuer ?? true);
    this.singleUse.set(p?.singleUseSubjectTokens ?? true);
    this.tolerated.set((p?.toleratedAudiences ?? []).join('\n'));
    this.protectionClaim.set((roles.protection ?? []).join('\n'));
    this.repositoryClaim.set((roles.repositoryId ?? []).join('\n'));
    this.refClaim.set((roles.ref ?? []).join('\n'));
    this.environmentClaim.set((roles.environment ?? []).join('\n'));
    this.host.set(p?.hosts[0]?.id ?? '');
    this.hostValue.set('');
    if (p) this.fillUrl();
    else this.url.set('https://');
  }

  /**
   * Tests the issuer as entered, before it is saved, stage by stage (R-CI-002, R-UI-288, `issuers:test`): the connection, its discovery
   * document and its keys.
   */
  protected async testConnection(): Promise<void> {
    if (this.testing()) return;
    this.testing.set(true);
    this.testRun.set(NO_RUN);
    this.testError.set(null);
    const abort = new AbortController();
    this.testAbort = abort;
    try {
      const result = await this.api.testIssuer(
        { ...this.body(), name: this.body().name || 'connection-test' },
        (run) => {
          if (!abort.signal.aborted) this.testRun.set(run);
        },
        abort.signal,
      );
      if (abort.signal.aborted) return;
      this.testRun.set(finishedRun(result));
      this.testedAt.set(new Date());
    } catch (e) {
      if (!abort.signal.aborted) {
        this.testRun.set(NO_RUN);
        this.testError.set(asApiError(e));
      }
    } finally {
      if (this.testAbort === abort) {
        this.testing.set(false);
        this.testAbort = null;
      }
    }
  }

  /** The entries kept across a re-authentication (R-UI-042) fill the form again. */
  private restoreDraft(): void {
    if (this.readonly()) return;
    const d = this.drafts.take<CiIssuerInput & { validate?: boolean }>();
    if (!d || typeof d !== 'object') return;
    this.name.set(d.name);
    this.url.set(d.issuer);
    this.description.set(d.description ?? '');
    this.enabled.set(d.enabled ?? true);
    this.availableToProjects.set(d.availableToProjects ?? false);
    this.audiences.set((d.allowedAudiences ?? []).join('\n'));
    this.exclusiveAudience.set(d.exclusiveAudience ?? true);
    this.publicIssuer.set(d.publicIssuer ?? true);
    this.pinClaims.set((d.pinClaims ?? []).join('\n'));
    this.requiredClaims.set((d.requiredClaims ?? []).join('\n'));
    this.algorithmSet.set(d.allowedAlgorithms ?? ['RS256']);
    this.discoveryUrl.set(d.discoveryUrl ?? '');
    this.jwksUri.set(d.jwksUri ?? '');
    this.clockSkew.set(String(d.clockSkewSeconds ?? 60));
    this.maxTtl.set(d.maxTtlSeconds ? String(d.maxTtlSeconds) : '');
    this.singleUse.set(d.singleUseSubjectTokens ?? false);
    this.useOutboundProxy.set(d.useOutboundProxy ?? false);
    this.caBundleRef.set(d.caBundleRef ?? '');
    if (d.browseProvider !== undefined) {
      this.browseProvider.set(d.browseProvider ?? '');
      this.browseTouched = true;
    }
    this.validate.set(d.validate ?? true);
    this.kind.set(d.kind);
    this.recipe.set(d.recipe ?? '');
    this.tolerated.set((d.toleratedAudiences ?? []).join('\n'));
    this.protectionClaim.set((d.protectionClaim ?? []).join('\n'));
    this.repositoryClaim.set((d.repositoryClaim ?? []).join('\n'));
    this.refClaim.set((d.refClaim ?? []).join('\n'));
    this.environmentClaim.set((d.environmentClaim ?? []).join('\n'));
    this.notifier.status($localize`:@@ci.form.draft-restored:Your entries were restored. Save the issuer again.`);
  }

  private load(i: CiIssuer): void {
    this.name.set(i.name);
    this.url.set(i.issuer);
    this.description.set(i.description);
    this.enabled.set(i.enabled);
    this.availableToProjects.set(i.availableToProjects);
    this.audiences.set(i.allowedAudiences.join('\n'));
    this.exclusiveAudience.set(i.exclusiveAudience);
    this.publicIssuer.set(i.publicIssuer);
    this.pinClaims.set(i.pinClaims.join('\n'));
    this.requiredClaims.set(i.requiredClaims.join('\n'));
    this.algorithmSet.set(i.allowedAlgorithms);
    this.discoveryUrl.set(i.discoveryUrl ?? '');
    this.jwksUri.set(i.jwksUri ?? '');
    this.clockSkew.set(String(i.clockSkewSeconds));
    this.maxTtl.set(i.maxTtlSeconds ? String(i.maxTtlSeconds) : '');
    this.singleUse.set(i.singleUseSubjectTokens);
    this.useOutboundProxy.set(i.useOutboundProxy);
    this.caBundleRef.set(i.caBundleRef ?? '');
    this.browseProvider.set(i.browseProvider ?? '');
    this.browseTouched = true;
    this.kind.set(i.kind);
    this.recipe.set(i.recipe ?? '');
    this.tolerated.set(i.toleratedAudiences.join('\n'));
    this.protectionClaim.set((i.protectionClaim ?? []).join('\n'));
    this.repositoryClaim.set((i.repositoryClaim ?? []).join('\n'));
    this.refClaim.set((i.refClaim ?? []).join('\n'));
    this.environmentClaim.set((i.environmentClaim ?? []).join('\n'));
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }

  protected toggleAlgorithm(a: string, on: boolean): void {
    this.algorithmSet.update((set) => (on ? [...set, a] : set.filter((x) => x !== a)));
  }

  private body(): CiIssuerInput {
    const skew = Number.parseInt(this.clockSkew(), 10);
    const ttl = Number.parseInt(this.maxTtl(), 10);
    const audiences = toLines(this.audiences());
    const required = toLines(this.requiredClaims());
    const pins = toLines(this.pinClaims());
    const generic = this.kind() === 'generic';
    return {
      name: this.name().trim(),
      kind: this.kind(),
      ...(generic
        ? {
            recipe: this.recipe(),
            protectionClaim: toPath(this.protectionClaim()),
            repositoryClaim: toPath(this.repositoryClaim()),
            refClaim: toPath(this.refClaim()),
            environmentClaim: toPath(this.environmentClaim()),
          }
        : {}),
      toleratedAudiences: toLines(this.tolerated()),
      issuer: this.url().trim(),
      description: this.description().trim(),
      enabled: this.enabled(),
      discoveryUrl: this.discoveryUrl().trim() || null,
      jwksUri: this.jwksUri().trim() || null,
      ...(audiences.length > 0 ? { allowedAudiences: audiences } : {}),
      exclusiveAudience: this.exclusiveAudience(),
      allowedAlgorithms: this.algorithmSet() as CiIssuerInput['allowedAlgorithms'],
      allowedTyp: this.issuer()?.allowedTyp ?? ['JWT'],
      allowMissingTyp: this.issuer()?.allowMissingTyp ?? true,
      clockSkewSeconds: Number.isFinite(skew) ? skew : 60,
      ...(required.length > 0 ? { requiredClaims: required } : {}),
      publicIssuer: this.publicIssuer(),
      ...(pins.length > 0 ? { pinClaims: pins } : {}),
      singleUseSubjectTokens: this.singleUse(),
      maxTtlSeconds: Number.isFinite(ttl) && ttl > 0 ? ttl : null,
      caBundleRef: this.caBundleRef().trim() || null,
      useOutboundProxy: this.useOutboundProxy(),
      availableToProjects: this.availableToProjects(),
      browseProvider: this.browseKind() ? this.browseProvider() : '',
    };
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    this.attempted.set(true);
    if (this.nameProblem() || this.urlProblem()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const stored = this.issuer();
      if (stored === null) {
        const input: CiIssuerCreate = { ...this.body(), validate: this.validate() };
        const created = await this.api.createIssuer(input);
        this.marks.clear();
        this.notifier.status($localize`:@@ci.form.created:CI issuer created.`);
        this.saved.emit(created);
        return;
      }
      const body = this.body();
      const patch = changedMembers(body, stored);
      if (Object.keys(patch).length === 0) return;
      const result = await this.conflicts.save<CiIssuer>({
        etag: this.etag(),
        patch,
        fields: issuerConflictFields(),
        send: (etag, current) =>
          this.api.replaceIssuer(
            stored.name,
            current === null
              ? body
              : overwriteBody(body, patch, current, stored, ['allowedAudiences', 'requiredClaims', 'pinClaims', 'toleratedAudiences']),
            etag,
          ),
        reload: () => this.api.getIssuer(stored.name),
      });
      if (result.outcome === 'dismissed') return;
      if (result.outcome === 'saved') {
        this.marks.clear();
        this.notifier.status($localize`:@@ci.form.saved:CI issuer saved.`);
      }
      this.saved.emit(result.current);
    } catch (e) {
      const error = asApiError(e);
      if (error.code === 'reauthentication_required') this.drafts.keep({ ...this.body(), validate: this.validate() });
      this.error.set(error);
    } finally {
      this.busy.set(false);
    }
  }
}
