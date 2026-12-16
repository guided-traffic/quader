import { TestBed } from '@angular/core/testing';
import { Type } from '@angular/core';
import { Router } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { FakeCiApi, sampleMapping } from '../../api/testing/fakes-ci';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { NPM_REPOSITORIES, NUGET_REPOSITORIES } from '../../api/testing/fakes-packages';
import { AgentForms, lacks, rowDialog } from '../../shared/agent-fill';
import { RenderOptions, applyFilters, buttonByText, filterDrawer, inProject, openFilters, renderScreen, settle, typeInto } from '../../testing/screen';
import { IssuerDetail } from '../ci/issuer-detail';
import { PipelineList } from '../ci/pipeline-list';
import { ProvisioningList } from '../ci/provisioning-list';
import { PolicyEditor } from '../permissions/policy-editor';
import { ServiceAccountDetail } from '../service-accounts/service-account-detail';
import { ServiceAccountList } from '../service-accounts/service-account-list';
import { MalwareFinds } from '../vulnerabilities/malware-finds';
import { SignatureRefusals } from '../vulnerabilities/signature-refusals';
import { VulnerabilityReport } from '../vulnerabilities/vulnerability-report';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
type Screen = Awaited<ReturnType<typeof renderScreen>>;

/** An every-job mapping of the issuer, so that its Stop has something to stop. */
const everyJob = (get: Get): void => {
  const ci = get(CiApi) as FakeCiApi;
  ci.mappings = [...ci.mappings, sampleMapping({ name: 'every-job', tier: 'every-job', priority: 1, match: { everyJob: true }, version: 3 })];
};

/** The vulnerability report of project web, as its own spec opens it. */
const report = (capabilities: readonly string[]): RenderOptions =>
  inProject(
    {
      capabilities,
      inputs: { status: ['needs_triage'] },
      setup: (get) => void ((get(RepositoriesApi) as FakeRepositoriesApi).repositories = [...NPM_REPOSITORIES, ...NUGET_REPOSITORIES]),
    },
    '/projects/web/vulnerabilities',
  );

/** A view's opener of a form: the state it refuses in and the sentence the model reads, and the state it opens in, if any. */
interface OpenerCase {
  readonly form: string;
  readonly view: Type<unknown>;
  /** What the test's name calls the view. */
  readonly on: string;
  readonly refused: RenderOptions & { readonly before?: (s: Screen) => Promise<void> };
  readonly reason: string;
  readonly opens?: RenderOptions & { readonly before?: (s: Screen) => Promise<void> };
}

const ISSUER = { inputs: { issuer: 'gitlab-com' } };
const NOTHING_TO_STOP = 'Every job of this issuer reads nothing: there is nothing to stop.';
const REVOKE_FILTERS =
  'The revoke acts on the applied filters: apply the issuer and one of project ID, pipeline ID, job ID or mapping first, and no other filter.';
const MAY_NOT_ACCOUNT = "Only an Owner of the account's project or a holder of identities:write changes this account.";

const CASES: readonly OpenerCase[] = [
  { form: 'createServiceAccount', view: ServiceAccountList, on: 'the service account list', refused: { capabilities: ['identities:read'] }, reason: lacks('identities:write'), opens: {} },
  { form: 'deleteCiIssuer', view: IssuerDetail, on: "an issuer's page", refused: { ...ISSUER, capabilities: ['ci:read'] }, reason: lacks('ci:write'), opens: ISSUER },
  { form: 'deleteCiEveryJob', view: IssuerDetail, on: "an issuer's page", refused: ISSUER, reason: NOTHING_TO_STOP },
  { form: 'deleteCiEveryJob', view: IssuerDetail, on: "an issuer's page", refused: { ...ISSUER, capabilities: ['ci:read'], setup: everyJob }, reason: lacks('ci:write'), opens: { ...ISSUER, setup: everyJob } },
  {
    form: 'revokeCiIssuances',
    view: IssuerDetail, on: "an issuer's page",
    refused: { inputs: { issuer: 'gitlab-com', tab: 'issuances' } },
    reason: REVOKE_FILTERS,
    opens: {
      inputs: { issuer: 'gitlab-com', tab: 'issuances' },
      before: async ({ fixture, root }) => {
        await openFilters(fixture, root);
        typeInto(filterDrawer()!, 'Job ID', '98765');
        await applyFilters(fixture);
      },
    },
  },
  {
    form: 'putCiProvisioning',
    view: ProvisioningList, on: 'the provisioning list',
    refused: { capabilities: ['ci:read', 'roles:read'] },
    reason: 'Choosing a provisioning pipeline needs ci:write and roles:write.',
    opens: { capabilities: ['ci:read', 'ci:write', 'roles:read', 'roles:write'] },
  },
  { form: 'replaceCiMapping', view: PipelineList, on: 'the pipeline list', refused: {}, reason: "Each mapping has Edit in the menu of its row, which opens the editor for it: tell the user which row's menu to use." },
  { form: 'disableServiceAccount', view: ServiceAccountDetail, on: "a service account's page", refused: { inputs: { name: 'ci-bot' }, capabilities: ['identities:read'] }, reason: MAY_NOT_ACCOUNT, opens: { inputs: { name: 'ci-bot' } } },
  { form: 'deleteServiceAccount', view: ServiceAccountDetail, on: "a service account's page", refused: { inputs: { name: 'ci-bot' }, capabilities: ['identities:read'] }, reason: MAY_NOT_ACCOUNT, opens: { inputs: { name: 'ci-bot' } } },
  {
    form: 'deletePermissionPolicy',
    view: PolicyEditor, on: "a policy's page",
    refused: { inputs: { name: 'team-web-publish' }, capabilities: ['policies:read'] },
    reason: 'Deleting the policy needs policies:write or the Owner role of its project.',
    opens: { inputs: { name: 'team-web-publish' } },
  },
  { form: 'setVulnerabilityFindingsStatus', view: VulnerabilityReport, on: 'the vulnerability report', refused: report(['repositories:read-config']), reason: lacks('vulnerabilities:triage') },
  {
    form: 'setVulnerabilityFindingsStatus',
    view: VulnerabilityReport, on: 'the vulnerability report',
    refused: report(['vulnerabilities:triage', 'settings:read']),
    reason: 'The dialog changes the findings selected in the list, and none is: tell the user to tick the findings first.',
    opens: {
      ...report(['vulnerabilities:triage', 'settings:read']),
      before: async ({ fixture, root }) => {
        buttonByText(root, 'Select all loaded findings').click();
        await settle(fixture);
      },
    },
  },
  { form: 'createSignatureRelease', view: SignatureRefusals, on: 'the signature refusals', refused: {}, reason: rowDialog('refused artifact', 'Release for this repository') },
  { form: 'createMalwareRelease', view: MalwareFinds, on: 'the malware finds', refused: {}, reason: rowDialog('find that is not released', 'Release') },
];

const panes = (): number => document.querySelectorAll('.cdk-overlay-container .cdk-overlay-pane').length;

describe('The openers of the CI, service account, permission and vulnerability views (R-AGENT-011)', () => {
  for (const c of CASES) {
    it(`R-AGENT-011 ${c.form} on ${c.on}: refused with "${c.reason.slice(0, 60)}…"${c.opens ? ', and opened where the view offers it' : ''}`, async () => {
      const refused = await renderScreen(c.view, c.refused);
      await c.refused.before?.(refused);
      expect(TestBed.inject(AgentForms).open(c.form)).toBe(c.reason);
      if (!c.opens) return;
      const opened = await renderScreen(c.view, c.opens);
      await c.opens.before?.(opened);
      const before = panes();
      expect(TestBed.inject(AgentForms).open(c.form)).toBe(true);
      await settle(opened.fixture);
      expect(panes()).toBeGreaterThan(before);
    });
  }

  it("R-AGENT-011 an issuer's settings and what every job reads open their tab", async () => {
    await renderScreen(IssuerDetail, ISSUER);
    const forms = TestBed.inject(AgentForms);
    // The tab follows the address, which the test's host does not bind back: the opener's navigation is what it does.
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    expect(forms.open('replaceCiIssuer')).toBe(true);
    expect(navigate).toHaveBeenLastCalledWith([], expect.objectContaining({ queryParams: { tab: 'settings' } }));
    expect(forms.open('putCiEveryJob')).toBe(true);
    expect(navigate).toHaveBeenLastCalledWith([], expect.objectContaining({ queryParams: { tab: 'mappings' } }));
  });
});

