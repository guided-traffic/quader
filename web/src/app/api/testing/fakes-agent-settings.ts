import { Injectable, Provider } from '@angular/core';
import {
  AgentEndpointTestRequest,
  AgentEndpointTestResult,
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

/** The assistant's setting of a fresh installation: no endpoint, every signed-in user, no visitor, the limits at their defaults. */
export function agentSettings(over: Partial<AgentSettings> = {}): AgentSettings {
  return {
    endpointUrl: '',
    model: '',
    serviceName: '',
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
 * (`400 agent_endpoint_insecure`), and a test that answers `testResult`. `failure` makes the next call fail.
 */
@Injectable()
export class FakeAgentSettingsApi extends AgentSettingsApi {
  settings: AgentSettings = agentSettings();
  testResult: AgentEndpointTestResult = { verdict: 'accepted', httpStatus: 200, models: ['qwen3-coder', 'llama-4'], modelListed: true, durationMs: 120, error: null };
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
          errors: [{ pointer: '/endpointUrl', code: 'agent_endpoint_insecure', detail: 'is https, or http to a loopback address' }],
        },
        null,
      );
    }
    const endpointUrl = patch.endpointUrl ?? old.endpointUrl;
    const model = patch.model ?? old.model;
    // As the server: a name that is the endpoint's host, or none, is stored as none and answered as the host.
    const host = (u: string): string => (URL.canParse(u) ? new URL(u).hostname.toLowerCase() : '');
    const name = patch.serviceName ?? (old.serviceName === host(old.endpointUrl) ? '' : old.serviceName);
    const s: AgentSettings = {
      ...old,
      endpointUrl,
      model,
      serviceName: name === '' || name.toLowerCase() === host(endpointUrl) ? host(endpointUrl) : name,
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

  async test(request: AgentEndpointTestRequest): Promise<AgentEndpointTestResult> {
    this.calls.push({ op: 'test', body: request });
    this.fail();
    return { ...this.testResult, modelListed: request.model !== undefined && this.testResult.models.includes(request.model) };
  }
}

/** The fake of the assistant's setting; `provideFakeApis` spreads it. */
export function provideAgentSettingsFakes(): Provider[] {
  return [{ provide: AgentSettingsApi, useClass: FakeAgentSettingsApi }];
}
