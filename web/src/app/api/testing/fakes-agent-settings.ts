import { Injectable, Provider } from '@angular/core';
import {
  AgentEndpointTestRequest,
  AgentEndpointTestResult,
  AgentSettings,
  AgentSettingsApi,
  AgentSettingsPatch,
  LoadedAgentSettings,
} from '../agent-settings-api';
import { ApiError } from '../problem';

/** The assistant's setting of a fresh installation: no endpoint, the daily limits at their defaults. */
export function agentSettings(over: Partial<AgentSettings> = {}): AgentSettings {
  return {
    endpointUrl: '',
    model: '',
    apiKey: null,
    docsSearchUrl: '',
    docsSearchDeclared: false,
    limits: { turnsPerDay: 200, tokensPerDay: 2_000_000 },
    available: false,
    revision: 1,
    updatedAt: '2026-12-16T09:00:00Z',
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
    const s: AgentSettings = {
      ...old,
      endpointUrl,
      model,
      ...(patch.apiKey === null || endpointUrl === '' ? { apiKey: null } : patch.apiKey ? { apiKey: { set: true } } : {}),
      ...(patch.docsSearchUrl !== undefined ? { docsSearchUrl: patch.docsSearchUrl } : {}),
      limits: { ...old.limits, ...patch.limits },
      available: endpointUrl !== '' && model !== '',
      revision: old.revision + 1,
    };
    this.settings = s;
    return { settings: s, etag: `"${s.revision}"` };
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
