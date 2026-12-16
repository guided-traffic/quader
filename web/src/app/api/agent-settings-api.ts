import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/* The assistant's model endpoint, an instance setting (tag `agent`, agent.md R-AGENT-001). */

/** The setting as the API answers it: the key as `{"set": true}` or its reference, never the value. */
export type AgentSettings = Schema<'AgentSettings'>;
/** A JSON merge patch: a member left out stays, `apiKey: null` removes the key. */
export type AgentSettingsPatch = Schema<'AgentSettingsPatch'>;
/** The endpoint to test, as the form holds it. */
export type AgentEndpointTestRequest = Schema<'AgentEndpointTestRequest'>;
/** What the endpoint answered to the list of its models. */
export type AgentEndpointTestResult = Schema<'AgentEndpointTestResult'>;

/** The setting read with its `ETag`, which a patch sends back (R-API-012). */
export interface LoadedAgentSettings {
  readonly settings: AgentSettings;
  readonly etag: string;
}

/**
 * The assistant's setting (`settings:read` to read, `settings:write` to change and to test). A refusal is an `ApiError`:
 * `400 agent_endpoint_insecure` for an endpoint that is neither https nor http on the machine itself, `409 managed_by_config` for the
 * docs address the configuration declares.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAgentSettingsApi) })
export abstract class AgentSettingsApi {
  abstract get(): Promise<LoadedAgentSettings>;
  abstract update(patch: AgentSettingsPatch, etag: string): Promise<LoadedAgentSettings>;
  abstract test(request: AgentEndpointTestRequest): Promise<AgentEndpointTestResult>;
}

const SETTINGS = '/api/v1/settings/agent';

@Injectable()
export class HttpAgentSettingsApi extends AgentSettingsApi {
  private readonly client = inject(ApiClient);

  private loaded(res: { readonly body: AgentSettings; readonly etag?: string | null }): LoadedAgentSettings {
    return { settings: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async get(): Promise<LoadedAgentSettings> {
    return this.loaded(await this.client.getJson<AgentSettings>(SETTINGS));
  }

  async update(patch: AgentSettingsPatch, etag: string): Promise<LoadedAgentSettings> {
    return this.loaded(await this.client.patch<AgentSettings>(SETTINGS, patch, etag));
  }

  async test(request: AgentEndpointTestRequest): Promise<AgentEndpointTestResult> {
    return (await this.client.post<AgentEndpointTestResult>(`${SETTINGS}/test`, request)).body;
  }
}
