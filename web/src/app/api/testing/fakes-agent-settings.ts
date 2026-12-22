import { Injectable, Provider } from '@angular/core';
import {
  AgentEndpointTestRequest,
  AgentAccessEntry,
  AgentSettings,
  AgentSettingsApi,
  AgentSettingsPatch,
  AgentUsageList,
  AgentUsageQuery,
  AgentUsageRow,
  LoadedAgentSettings,
} from '../agent-settings-api';
import { ApiError } from '../problem';
import { ConnectionTestResult, ConnectionTestRun, ConnectionTestStage } from '../connection-test';

/** A stage of a connection test; passed, without facts, unless `over` says otherwise. */
export function testStage(name: string, over: Partial<ConnectionTestStage> = {}): ConnectionTestStage {
  return { name, state: 'passed', reason: null, detail: null, facts: [], durationMs: 3, exchange: null, ...over };
}

/** The endpoint test of a reachable endpoint over https whose model calls the tool: every stage passed. */
export function agentTestPassed(): ConnectionTestResult {
  return {
    passed: true,
    durationMs: 1840,
    stages: [
      testStage('address', {
        facts: [
          { name: 'url', value: 'https://models.example.com/v1/models' },
          { name: 'scheme', value: 'https' },
        ],
      }),
      testStage('dns', {
        facts: [
          { name: 'name', value: 'models.example.com' },
          { name: 'addresses', value: '203.0.113.7' },
        ],
      }),
      testStage('tcp', { facts: [{ name: 'address', value: '203.0.113.7:443' }] }),
      testStage('tls', {
        facts: [
          { name: 'version', value: 'TLS 1.3' },
          { name: 'verifiedBy', value: 'system' },
        ],
      }),
      testStage('http', { facts: [{ name: 'status', value: '401 Unauthorized' }] }),
      testStage('authentication', { facts: [{ name: 'keyRequired', value: 'yes' }] }),
      testStage('models', {
        facts: [
          { name: 'count', value: '2' },
          { name: 'listed', value: 'yes' },
        ],
      }),
      testStage('tool_call', { durationMs: 1620, facts: [{ name: 'called', value: 'current_time' }] }),
    ],
  };
}

/** The assistant's setting of a fresh installation: no endpoint, every signed-in user, no visitor, the limits at their defaults. */
export function agentSettings(over: Partial<AgentSettings> = {}): AgentSettings {
  return {
    endpointUrl: '',
    model: '',
    apiKey: null,
    docsSearchUrl: '',
    docsSearchDeclared: false,
    access: { signedIn: true, anonymous: false, anonymousAvailable: true, allow: [], deny: [] },
    limits: {
      turnsPerDay: 200,
      tokensPerDay: 2_000_000,
      usageRetentionDays: 90,
      anonymous: { turnsPerHour: 20, tokensPerDay: 200_000, turnsAtOnce: 4 },
    },
    available: false,
    revision: 1,
    updatedAt: '2026-12-16T09:00:00Z',
    ...over,
  };
}

/** A listed user or group of the fakes, by its reference. */
function entryOf(ref: string): AgentAccessEntry {
  const [kind, name] = ref.split(':') as ['user' | 'group', string];
  return { ref, kind, name, displayName: kind === 'user' ? name.charAt(0).toUpperCase() + name.slice(1) : null };
}

/** A caller's sums of the fakes' usage. */
export function agentUsageRow(over: Partial<AgentUsageRow> = {}): AgentUsageRow {
  return {
    kind: 'user',
    ref: 'user:priya',
    name: 'priya',
    displayName: 'Priya Raman',
    turns: 12,
    promptTokens: 48_200,
    completionTokens: 3_100,
    toolCalls: 19,
    lastUsedAt: '2026-12-16T08:40:00Z',
    ...over,
  };
}

/**
 * The assistant's setting in memory: a patch that needs the loaded `ETag` and refuses plain http to another host
 * (`400 agent_endpoint_insecure`), and a test that streams `testResult`'s stages and answers it. `failure` makes the next call fail.
 */
@Injectable()
export class FakeAgentSettingsApi extends AgentSettingsApi {
  settings: AgentSettings = agentSettings();
  testResult: ConnectionTestResult = agentTestPassed();
  failure: ApiError | null = null;
  /** The rows the usage read answers, sorted and paged as the server does. */
  usageRows: AgentUsageRow[] = [];
  readonly calls: { op: string; body?: unknown }[] = [];

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  async get(): Promise<LoadedAgentSettings> {
    this.fail();
    return { settings: this.settings, etag: `"${this.settings.revision}"` };
  }

  async update(patch: AgentSettingsPatch, etag: string): Promise<LoadedAgentSettings> {
    this.calls.push({ op: 'update', body: patch });
    this.fail();
    const old = this.settings;
    if (etag !== `"${old.revision}"`) throw new ApiError(412, { code: 'precondition_failed', detail: 'The setting changed.' }, null);
    if (patch.endpointUrl?.startsWith('http://') && !/^http:\/\/(localhost|127\.)/.test(patch.endpointUrl)) {
      throw new ApiError(
        400,
        {
          code: 'agent_endpoint_insecure',
          detail: 'The address is plain http to a host that is not a loopback address.',
          errors: [{ pointer: '/endpointUrl', code: 'invalid_value', reason: 'https_required', detail: 'is https, or http to a loopback address' }],
        },
        null,
      );
    }
    const endpointUrl = patch.endpointUrl ?? old.endpointUrl;
    const model = patch.model ?? old.model;
    const s: AgentSettings = {
      ...old,
      endpointUrl,
      model,
      ...(patch.apiKey === null || endpointUrl === '' ? { apiKey: null } : patch.apiKey ? { apiKey: { set: true } } : {}),
      ...(patch.docsSearchUrl !== undefined ? { docsSearchUrl: patch.docsSearchUrl } : {}),
      access: {
        ...old.access,
        ...(patch.access?.signedIn !== undefined ? { signedIn: patch.access.signedIn } : {}),
        ...(patch.access?.anonymous !== undefined ? { anonymous: patch.access.anonymous } : {}),
        ...(patch.access?.allow ? { allow: patch.access.allow.map(entryOf) } : {}),
        ...(patch.access?.deny ? { deny: patch.access.deny.map(entryOf) } : {}),
      },
      limits: {
        ...old.limits,
        ...(patch.limits?.turnsPerDay !== undefined ? { turnsPerDay: patch.limits.turnsPerDay } : {}),
        ...(patch.limits?.tokensPerDay !== undefined ? { tokensPerDay: patch.limits.tokensPerDay } : {}),
        ...(patch.limits?.usageRetentionDays !== undefined ? { usageRetentionDays: patch.limits.usageRetentionDays } : {}),
        anonymous: { ...old.limits.anonymous, ...patch.limits?.anonymous },
      },
      available: endpointUrl !== '' && model !== '',
      revision: old.revision + 1,
    };
    this.settings = s;
    return { settings: s, etag: `"${s.revision}"` };
  }

  async usage(query: AgentUsageQuery): Promise<AgentUsageList> {
    this.calls.push({ op: 'usage', body: query });
    this.fail();
    const sort = query.sort ?? '-promptTokens';
    const field = sort.replace(/^-/, '') as keyof AgentUsageRow;
    const dir = sort.startsWith('-') ? -1 : 1;
    const rows = [...this.usageRows].sort((a, b) => {
      const x = a[field] ?? '';
      const y = b[field] ?? '';
      return (x < y ? -1 : x > y ? 1 : 0) * dir;
    });
    const sums = rows.reduce(
      (s, r) => ({
        turns: s.turns + r.turns,
        promptTokens: s.promptTokens + r.promptTokens,
        completionTokens: s.completionTokens + r.completionTokens,
        toolCalls: s.toolCalls + r.toolCalls,
      }),
      { turns: 0, promptTokens: 0, completionTokens: 0, toolCalls: 0 },
    );
    return { from: query.from ?? '2026-12-10', to: query.to ?? '2026-12-16', sums, items: rows, nextCursor: null };
  }

  /** Hands `testResult`'s stages to `progress` one by one, as the stream does, then answers it. */
  async test(request: AgentEndpointTestRequest, progress: (run: ConnectionTestRun) => void): Promise<ConnectionTestResult> {
    this.calls.push({ op: 'test', body: request });
    this.fail();
    const planned = this.testResult.stages.map((s) => s.name);
    let run: ConnectionTestRun = { planned, stages: [], result: null };
    progress(run);
    for (const stage of this.testResult.stages.filter((s) => s.state !== 'not_reached')) {
      run = { ...run, stages: [...run.stages, stage] };
      progress(run);
    }
    return this.testResult;
  }
}

/** The fake of the assistant's setting; `provideFakeApis` spreads it. */
export function provideAgentSettingsFakes(): Provider[] {
  return [{ provide: AgentSettingsApi, useClass: FakeAgentSettingsApi }];
}
