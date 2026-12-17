import { reasonPhrase } from '../../api/problem';
import { ConnectionTestRun, ConnectionTestStage } from '../../api/connection-test';
import { FAILURE_WORDS, timeText } from '../failure-report';

/*
 * The words of a connection test in stages (api-and-ui.md R-UI-288) and the report **Copy report** copies. The server names a stage,
 * a reason and a fact by a code and a value that is data; the reader reads them here in the reader's language. A code without words
 * (a stage of a protocol added later) shows as the server names it. A connection test added later adds its stages' titles, its
 * reasons and its facts to these tables.
 */

const STAGES: Readonly<Record<string, string>> = {
  address: $localize`:@@conntest.stage.address:Address`,
  dns: $localize`:@@conntest.stage.dns:DNS`,
  tcp: $localize`:@@conntest.stage.tcp:TCP`,
  tls: $localize`:@@conntest.stage.tls:TLS`,
  http: $localize`:@@conntest.stage.http:HTTP`,
  authentication: $localize`:@@conntest.stage.authentication:Authentication`,
  models: $localize`:@@conntest.stage.models:Models`,
  tool_call: $localize`:@@conntest.stage.tool-call:Tool call`,
};

const STATES: Readonly<Record<ConnectionTestStage['state'], string>> = {
  passed: $localize`:@@conntest.state.passed:Passed`,
  failed: $localize`:@@conntest.state.failed:Failed`,
  skipped: $localize`:@@conntest.state.skipped:Skipped`,
  not_reached: $localize`:@@conntest.state.not-reached:Not reached`,
};

const REASONS: Readonly<Record<string, string>> = {
  egress_denied: $localize`:@@conntest.reason.egress-denied:The address policy of Quader's outbound connections refuses this address.`,
  proxy_unknown: $localize`:@@conntest.reason.proxy-unknown:The outbound proxy this connection names does not exist.`,
  client_unavailable: $localize`:@@conntest.reason.client-unavailable:Quader could not send the request: its trust store or the outbound proxy's credential cannot be used on this replica.`,
  ip_address: $localize`:@@conntest.reason.ip-address:The address is an IP address: there is no name to resolve.`,
  name_not_found: $localize`:@@conntest.reason.name-not-found:The name does not exist in DNS.`,
  resolver_timeout: $localize`:@@conntest.reason.resolver-timeout:The DNS resolver did not answer in time.`,
  resolver_failed: $localize`:@@conntest.reason.resolver-failed:The DNS lookup failed.`,
  connection_refused: $localize`:@@conntest.reason.connection-refused:The server refused the connection: nothing listens on this port.`,
  unreachable: $localize`:@@conntest.reason.unreachable:The network has no route to the server.`,
  connect_failed: $localize`:@@conntest.reason.connect-failed:The connection could not be opened.`,
  proxy_refused: $localize`:@@conntest.reason.proxy-refused:The outbound proxy refused to open a tunnel to the server.`,
  plain_http: $localize`:@@conntest.reason.plain-http:Plain http: the connection has no TLS.`,
  certificate_unknown_authority: $localize`:@@conntest.reason.unknown-authority:The server's certificate is issued by a CA Quader does not trust.`,
  certificate_expired: $localize`:@@conntest.reason.expired:The server's certificate has expired.`,
  certificate_name_mismatch: $localize`:@@conntest.reason.name-mismatch:The server's certificate is not issued for this name.`,
  certificate_rejected: $localize`:@@conntest.reason.certificate-rejected:The server refused the client certificate, or asked for one.`,
  tls_failed: $localize`:@@conntest.reason.tls-failed:The TLS handshake failed.`,
  timeout: $localize`:@@conntest.reason.timeout:No answer in time.`,
  request_failed: $localize`:@@conntest.reason.request-failed:The request failed.`,
  agent_endpoint_insecure: $localize`:@@conntest.reason.agent-insecure:Plain http is allowed only to a loopback address: use https.`,
  server_error: $localize`:@@conntest.reason.server-error:The server answered with an error: the API does not answer at this address.`,
  not_found: $localize`:@@conntest.reason.not-found:There is no models list at this address: it ends before /models.`,
  http_status: $localize`:@@conntest.reason.http-status:The endpoint answered with an error.`,
  key_required: $localize`:@@conntest.reason.key-required:The endpoint wants a key, and none is given.`,
  key_refused: $localize`:@@conntest.reason.key-refused:The endpoint refused the key.`,
  model_not_listed: $localize`:@@conntest.reason.model-not-listed:The endpoint does not list the chosen model.`,
  no_model: $localize`:@@conntest.reason.no-model:No model is chosen.`,
  no_tool_call: $localize`:@@conntest.reason.no-tool-call:The model answered without calling the tool: tool calling may be off for this model or server.`,
  other_tool: $localize`:@@conntest.reason.other-tool:The model called another tool than the one offered.`,
};

const FACTS: Readonly<Record<string, string>> = {
  url: $localize`:@@conntest.fact.url:URL`,
  scheme: $localize`:@@conntest.fact.scheme:Scheme`,
  allowed: $localize`:@@conntest.fact.allowed:Allowed by the address policy`,
  refused: $localize`:@@conntest.fact.refused:Refused by the address policy`,
  policy: $localize`:@@conntest.fact.policy:Address policy`,
  proxy: $localize`:@@conntest.fact.proxy:Outbound proxy`,
  proxyName: $localize`:@@conntest.fact.proxy-name:Name of the proxy`,
  name: $localize`:@@conntest.fact.name:Name`,
  addresses: $localize`:@@conntest.fact.addresses:Addresses`,
  resolvedByProxy: $localize`:@@conntest.fact.resolved-by-proxy:Resolved by the proxy`,
  address: $localize`:@@conntest.fact.address:Answered at`,
  failedFirst: $localize`:@@conntest.fact.failed-first:Failed before`,
  proxyConnect: $localize`:@@conntest.fact.proxy-connect:The proxy's answer to CONNECT`,
  version: $localize`:@@conntest.fact.version:Version`,
  alpn: $localize`:@@conntest.fact.alpn:Application protocol`,
  names: $localize`:@@conntest.fact.names:Names of the certificate`,
  issuer: $localize`:@@conntest.fact.issuer:Issued by`,
  notAfter: $localize`:@@conntest.fact.not-after:Valid until`,
  verifiedBy: $localize`:@@conntest.fact.verified-by:Verified by`,
  trustStore: $localize`:@@conntest.fact.trust-store:Trust store`,
  clientCertificate: $localize`:@@conntest.fact.client-certificate:Client certificate`,
  request: $localize`:@@conntest.fact.request:Request`,
  status: $localize`:@@conntest.fact.status:Status`,
  protocol: $localize`:@@conntest.fact.protocol:Protocol`,
  server: $localize`:@@conntest.fact.server:Server`,
  keyRequired: $localize`:@@conntest.fact.key-required:Wants a key`,
  withoutKey: $localize`:@@conntest.fact.without-key:Without the key`,
  withKey: $localize`:@@conntest.fact.with-key:With the key`,
  count: $localize`:@@conntest.fact.count:Models listed`,
  models: $localize`:@@conntest.fact.models:Models`,
  model: $localize`:@@conntest.fact.model:Chosen model`,
  listed: $localize`:@@conntest.fact.listed:Listed by the endpoint`,
  tool: $localize`:@@conntest.fact.tool:Tool offered`,
  called: $localize`:@@conntest.fact.called:Tool called`,
};

const VALUES: Readonly<Record<string, string>> = {
  none: $localize`:@@conntest.value.none:None`,
  system: $localize`:@@conntest.value.system:System roots`,
  yes: $localize`:@@conntest.value.yes:Yes`,
  no: $localize`:@@conntest.value.no:No`,
  not_asked: $localize`:@@conntest.value.not-asked:Not asked for by the server`,
};

export const CONNECTION_TEST_WORDS = {
  copy: $localize`:@@error.copy-report:Copy report`,
  request: $localize`:@@conntest.exchange.request:Request`,
  status: FAILURE_WORDS.status,
  noAnswer: FAILURE_WORDS.noAnswer,
  headers: FAILURE_WORDS.headers,
  body: FAILURE_WORDS.body,
  serverMessage: FAILURE_WORDS.serverMessage,
  time: FAILURE_WORDS.time,
  reason: $localize`:@@conntest.reason:Reason`,
  bodyCut: $localize`:@@conntest.exchange.body-cut:The answer goes on beyond its first KiB.`,
} as const;

/** The title of a stage. */
export function stageTitle(name: string): string {
  return STAGES[name] ?? name;
}

/** A stage's state in words, for a screen reader and the report. */
export function stateText(state: ConnectionTestStage['state']): string {
  return STATES[state];
}

/** Why a stage failed or was skipped, in words; a reason without words is said as the general failure. */
export function reasonText(reason: string | null): string | null {
  if (reason === null) return null;
  return REASONS[reason] ?? $localize`:@@conntest.reason.other:The stage failed.`;
}

/** The label of a fact. */
export function factLabel(name: string): string {
  return FACTS[name] ?? name;
}

/** A fact's value: a word of the server's in the reader's language, each part of a list on its own; data stays as it is. */
export function factValue(value: string): { readonly text: string; readonly word: boolean } {
  const parts = value.split(', ');
  const word = parts.some((p) => p in VALUES);
  return { text: parts.map((p) => VALUES[p] ?? p).join(', '), word };
}

/** A stage's time: "12 ms", "1.4 s". */
export function durationText(ms: number, locale: string): string {
  if (ms < 1000) return `${ms}\u00a0ms`;
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(ms / 1000)}\u00a0s`;
}

/** "502 Bad Gateway", or no answer. */
export function exchangeStatus(status: number | null): string {
  if (status === null) return CONNECTION_TEST_WORDS.noAnswer;
  const phrase = reasonPhrase(status);
  return phrase ? `${status} ${phrase}` : String(status);
}

/** The test's heading: the number of its stages and how it stands. */
export function headingText(run: ConnectionTestRun): string {
  const total = Math.max(run.planned.length, run.stages.length);
  const result = run.result;
  if (result === null) {
    const at = Math.min(run.stages.length + 1, total);
    return $localize`:@@conntest.heading.running:Testing the connection: stage ${at}:at: of ${total}:total:`;
  }
  const failed = result.stages.findIndex((s) => s.state === 'failed');
  const stage = result.stages[failed];
  if (stage !== undefined)
    return $localize`:@@conntest.heading.failed:Failed at stage ${failed + 1}:at: of ${total}:total:: ${stageTitle(stage.name)}:stage:`;
  return $localize`:@@conntest.heading.passed:The connection works: ${total}:total:\u00a0stages passed`;
}

/** The report **Copy report** copies: the heading, the time, then every stage with its facts, its reason and its exchange. */
export function connectionTestReport(run: ConnectionTestRun, at: Date, locale: string): string {
  const w = CONNECTION_TEST_WORDS;
  const lines = [headingText(run), `${w.time}: ${timeText(at, locale)} (${at.toISOString()})`, ''];
  run.stages.forEach((s, i) => {
    const time = s.state === 'not_reached' ? '' : ` (${durationText(s.durationMs, locale)})`;
    lines.push(`${i + 1}. ${stageTitle(s.name)}: ${stateText(s.state)}${time}`);
    const reason = reasonText(s.reason);
    if (reason !== null) lines.push(`   ${w.reason}: ${reason}`);
    for (const f of s.facts) lines.push(`   ${factLabel(f.name)}: ${factValue(f.value).text}`);
    if (s.state === 'failed' && s.detail) lines.push(`   ${w.serverMessage}: ${s.detail}`);
    const ex = s.exchange;
    if (ex) {
      lines.push(
        `   ${w.request}: ${ex.method} ${ex.url}`,
        `   ${w.status}: ${exchangeStatus(ex.status)}`,
      );
      if (ex.header.length > 0) {
        lines.push(`   ${w.headers}:`);
        for (const h of ex.header) lines.push(`     ${h.name}: ${h.value}`);
      }
      if (ex.body) {
        lines.push(`   ${w.body}:`, ...ex.body.split('\n').map((l) => `     ${l}`));
        if (ex.bodyCut) lines.push(`     ${w.bodyCut}`);
      }
    }
  });
  return lines.join('\n');
}
