import { HttpClient } from '@angular/common/http';
import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { ConnectionTestResult, ConnectionTestRun, runConnectionTest } from './connection-test';
import { Schema, SortOf } from './types';

/* The assistant's model endpoint, an instance setting (tag `agent`, agent.md R-AGENT-001). */

/** The setting as the API answers it: the key as `{"set": true}` or its reference, never the value. */
export type AgentSettings = Schema<'AgentSettings'>;
/** A JSON merge patch: a member left out stays, `apiKey: null` removes the key. */
export type AgentSettingsPatch = Schema<'AgentSettingsPatch'>;
/** The endpoint to test, as the form holds it. */
export type AgentEndpointTestRequest = Schema<'AgentEndpointTestRequest'>;
/** A user or a group on the allow or the deny list, with its name. */
export type AgentAccessEntry = Schema<'AgentAccessEntry'>;
/** Each caller's sums of a period (R-AGENT-009), a page of them and the period's sums. */
export type AgentUsageList = Schema<'AgentUsageList'>;
/** One caller's sums: a user, or the visitors who are not signed in together. */
export type AgentUsageRow = Schema<'AgentUsageRow'>;

/** The named periods of the usage read; `from` and `to` name any other. */
export type AgentUsagePeriod = 'today' | '7d' | '30d' | '90d';

export type AgentUsageSort = SortOf<'/api/v1/agent/usage'>;

/** The question of the usage read: a named period or from and to (UTC days, both included), the sort, the page's cursor. */
export interface AgentUsageQuery {
  readonly period?: AgentUsagePeriod;
  readonly from?: string;
  readonly to?: string;
  readonly sort?: AgentUsageSort;
  readonly cursor?: string;
}

/** The setting read with its `ETag`, which a patch sends back (R-API-012). */
export interface LoadedAgentSettings {
  readonly settings: AgentSettings;
  readonly etag: string;
}

/**
 * The assistant's setting (`settings:read` to read, `settings:write` to change and to test). A refusal is an `ApiError`:
 * `400 agent_endpoint_insecure` for a saved endpoint that is neither https nor http on the machine itself (the test answers it as its
 * stage Address), `409 managed_by_config` for the docs address the Helm configuration declares, `409 agent_anonymous_unavailable` for
 * the visitors' switch while the default endpoint admits no request without a credential.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAgentSettingsApi) })
export abstract class AgentSettingsApi {
  abstract get(): Promise<LoadedAgentSettings>;
  abstract update(patch: AgentSettingsPatch, etag: string): Promise<LoadedAgentSettings>;
  /**
   * The endpoint test in stages (R-AGENT-001, R-UI-288): each stage handed to `progress` as it is decided, the result when it ends;
   * a refusal of the request (`400`, `422 secret_value_required`, `429`) rejects before the first stage.
   */
  abstract test(request: AgentEndpointTestRequest, progress: (run: ConnectionTestRun) => void, signal: AbortSignal): Promise<ConnectionTestResult>;
  /** Each caller's use of the assistant in a period (`usage:read`). */
  abstract usage(query: AgentUsageQuery): Promise<AgentUsageList>;
}

const SETTINGS = '/api/v1/settings/agent';

@Injectable()
export class HttpAgentSettingsApi extends AgentSettingsApi {
  private readonly client = inject(ApiClient);
  private readonly http = inject(HttpClient);

  private loaded(res: { readonly body: AgentSettings; readonly etag?: string | null }): LoadedAgentSettings {
    return { settings: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async get(): Promise<LoadedAgentSettings> {
    return this.loaded(await this.client.getJson<AgentSettings>(SETTINGS));
  }

  async update(patch: AgentSettingsPatch, etag: string): Promise<LoadedAgentSettings> {
    return this.loaded(await this.client.patch<AgentSettings>(SETTINGS, patch, etag));
  }

  test(request: AgentEndpointTestRequest, progress: (run: ConnectionTestRun) => void, signal: AbortSignal): Promise<ConnectionTestResult> {
    return runConnectionTest(this.http, `${SETTINGS}/test`, request, progress, signal);
  }

  async usage(query: AgentUsageQuery): Promise<AgentUsageList> {
    const params: Record<string, string> = {};
    for (const [k, v] of Object.entries(query)) if (typeof v === 'string' && v !== '') params[k] = v;
    return (await this.client.getJson<AgentUsageList>('/api/v1/agent/usage', { params })).body;
  }
}
