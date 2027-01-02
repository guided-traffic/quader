import { exchangeStatus, reasonText } from '../../shared/ui/connection-test-words';

/** One labelled fact of what an identity provider answered; `code` is data shown as sent, `note` the sentence under it. */
export interface ProviderFact {
  readonly name: 'endpoint' | 'answer' | 'code' | 'reason';
  readonly label: string;
  readonly text: string;
  readonly code: boolean;
  readonly note: string | null;
}

const ENDPOINTS: Readonly<Record<string, string>> = {
  authorization: $localize`:@@audit.idp.endpoint.authorization:Authorization endpoint`,
  token: $localize`:@@audit.idp.endpoint.token:Token endpoint`,
  userinfo: $localize`:@@audit.idp.endpoint.userinfo:Userinfo endpoint`,
};

/** Why there was no answer to use, beside the reasons a connection test has too. */
const FAILURES: Readonly<Record<string, string>> = {
  no_id_token: $localize`:@@audit.idp.failure.no-id-token:The answer holds no ID token.`,
  not_json: $localize`:@@audit.idp.failure.not-json:The answer is not JSON, the only form Quader reads.`,
  answer_unreadable: $localize`:@@audit.idp.failure.unreadable:The answer is not one JSON object that names each member once.`,
  client_secret_unreadable: $localize`:@@audit.idp.failure.secret:Quader could not read its own client secret, so it sent no request.`,
  endpoint_invalid: $localize`:@@audit.idp.failure.endpoint:The provider's discovery document names an address for this endpoint that cannot be used.`,
};

/** The failures before any request was sent: there is no answer to speak of. */
const UNSENT: ReadonlySet<string> = new Set(['client_secret_unreadable', 'endpoint_invalid']);

const INVALID_CLIENT = $localize`:@@audit.idp.invalid-client:The client ID or the client secret in Quader does not match the provider's.`;

/** What the identity provider answered of a failed sign-in (`auth.login.failed`, R-AUTH-006), as facts; none for every other event. */
export function providerFacts(details: Readonly<Record<string, unknown>>): readonly ProviderFact[] {
  const word = (name: string) => (typeof details[name] === 'string' ? (details[name] as string) : '');
  const endpoint = word('idp_endpoint');
  if (endpoint === '') return [];
  const status = typeof details['idp_status'] === 'number' ? details['idp_status'] : null;
  const code = word('idp_error_code');
  const failure = word('idp_failure');
  const out: ProviderFact[] = [
    { name: 'endpoint', label: $localize`:@@audit.idp.endpoint:Provider's endpoint`, text: ENDPOINTS[endpoint] ?? endpoint, code: false, note: null },
  ];
  if (status !== null || (failure !== '' && !UNSENT.has(failure))) {
    out.push({ name: 'answer', label: $localize`:@@audit.idp.answer:Provider's answer`, text: exchangeStatus(status), code: false, note: null });
  }
  if (code !== '') {
    // Only the token endpoint answers Quader's client; the code of the authorization endpoint comes with the browser's callback.
    const note = endpoint === 'token' && code === 'invalid_client' ? INVALID_CLIENT : null;
    out.push({ name: 'code', label: $localize`:@@audit.idp.code:Provider's error code`, text: code, code: true, note });
  }
  if (failure !== '') {
    const text = FAILURES[failure] ?? reasonText(failure) ?? failure;
    out.push({ name: 'reason', label: $localize`:@@audit.idp.reason:Cause`, text, code: false, note: null });
  }
  return out;
}
