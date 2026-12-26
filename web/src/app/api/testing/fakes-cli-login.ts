import { Injectable, Provider } from '@angular/core';
import { CliLogin, CliLoginApi, CliLoginApproval, CliLoginApproved } from '../cli-login-api';
import { ApiError } from '../problem';

/** A pending npm login as the approval page reads it: started a minute ago from the viewer's own address, nothing refused yet. */
export function sampleNpmLogin(over: Partial<CliLogin> = {}): CliLogin {
  return {
    publicId: 'pub-npm-1',
    kind: 'npm',
    status: 'pending',
    client: null,
    registry: 'web/npm-all',
    registryUrl: 'https://quader.example.com/api/npm/web/npm-all/',
    registryFound: true,
    userCode: null,
    host: 'quader.example.com',
    requestedAddress: '198.51.100.10',
    requestedUserAgent: 'npm/10.9.2 node/v22.12.0 linux x64 workspaces/false',
    requestedAt: '2026-12-06T20:38:00Z',
    expiresAt: '2026-12-06T20:48:00Z',
    viewerAddress: '198.51.100.10',
    addressDiffers: false,
    addressFamilyDiffers: false,
    decidedBy: null,
    token: {
      ttlSeconds: 30 * 86_400,
      ttlCapped: false,
      scope: null,
      registryScope: { repositories: [{ repositories: ['web/npm-all'], actions: ['read', 'deploy'] }] },
      selfRotatable: false,
    },
    refusedPolls: { count: 0, lastAddress: null, lastAt: null },
    ...over,
  };
}

/** A pending device login of a release script that asked for a self-rotating token. */
export function sampleDeviceLogin(over: Partial<CliLogin> = {}): CliLogin {
  return sampleNpmLogin({
    publicId: 'pub-device-1',
    kind: 'device',
    client: 'release-script',
    registry: null,
    registryUrl: null,
    registryFound: null,
    userCode: 'WDJB-MJHT',
    host: null,
    requestedUserAgent: 'curl/8.11.1',
    token: { ttlSeconds: 30 * 86_400, ttlCapped: false, scope: null, registryScope: null, selfRotatable: true },
    ...over,
  });
}

/** A pending Terraform login: terraform login or tofu login for the registry host, opened in the browser on the viewer's machine. */
export function sampleTerraformLogin(over: Partial<CliLogin> = {}): CliLogin {
  return sampleNpmLogin({
    publicId: 'pub-terraform-1',
    kind: 'terraform',
    client: 'terraform-cli',
    registry: null,
    registryUrl: null,
    registryFound: null,
    host: 'tf-registry.example.com',
    requestedUserAgent: 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
    token: {
      ttlSeconds: 30 * 86_400,
      ttlCapped: false,
      scope: { repositories: [{ repositories: ['@any:terraform'], actions: ['read'] }] },
      registryScope: null,
      selfRotatable: false,
    },
    ...over,
  });
}

/** The loopback address the fake's approval of a Terraform login answers, as the server builds it. */
export const TERRAFORM_REDIRECT = 'http://localhost:10003/login?code=c0de&state=0b9e1c5a';

/** A problem answer as the server writes it, with a request ID. */
export function cliLoginProblem(status: number, code: string, detail: string, retryAfterSeconds: number | null = null): ApiError {
  const requestId = `rid-cli-${status}`;
  return new ApiError(status, { status, code, detail, requestId }, requestId, retryAfterSeconds);
}

/** The 404 of a login that is gone: never started, expired, or decided and collected (`notFound` of internal/auth/clilogin). */
export const loginGone = (): ApiError =>
  cliLoginProblem(404, 'not_found', 'No command-line login with this address is waiting: it was never started, has expired or was decided and collected.');

/**
 * The approval API in memory (R-AUTH-034, R-AUTH-036): `logins` by public ID, `codes` from a user code to the login it finds (the
 * verification gives it the public ID it is stored under, as the server issues a new one). A decision changes the stored login as the
 * server does; a login decided before answers 409. `failure` makes the next call fail with it, `recordFailure` every read of the record.
 * Every call is recorded.
 */
@Injectable()
export class FakeCliLoginApi extends CliLoginApi {
  readonly logins = new Map<string, CliLogin>([['pub-npm-1', sampleNpmLogin()]]);
  readonly codes = new Map<string, CliLogin>([['WDJBMJHT', sampleDeviceLogin()]]);
  failure: ApiError | null = null;
  recordFailure: ApiError | null = null;
  /** The name the decisions are recorded under. */
  approver = 'alice';
  readonly calls: { op: string; publicId?: string; userCode?: string; approval?: CliLoginApproval }[] = [];

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  override async record(publicId: string): Promise<CliLogin> {
    this.calls.push({ op: 'record', publicId });
    this.fail();
    if (this.recordFailure) throw this.recordFailure;
    const login = this.logins.get(publicId);
    if (!login) throw loginGone();
    return login;
  }

  override async verify(userCode: string): Promise<CliLogin> {
    this.calls.push({ op: 'verify', userCode });
    this.fail();
    const login = this.codes.get(userCode.toUpperCase().replace(/[\s-]/g, ''));
    if (!login || login.status !== 'pending') {
      throw cliLoginProblem(404, 'not_found', 'No command-line login waits for this code: check it against the terminal, or start the login again if it expired.');
    }
    this.logins.set(login.publicId, login);
    return login;
  }

  override async approve(publicId: string, approval: CliLoginApproval): Promise<CliLoginApproved> {
    this.calls.push({ op: 'approve', publicId, approval });
    this.fail();
    const login = this.decidable(publicId);
    this.logins.set(publicId, {
      ...login,
      status: 'approved',
      decidedBy: this.approver,
      token: {
        ...login.token,
        ttlSeconds: approval.ttlSeconds ?? login.token.ttlSeconds,
        ttlCapped: false,
        scope: approval.scope ?? login.token.scope,
        selfRotatable: login.token.selfRotatable && approval.selfRotatable !== false,
      },
    });
    return login.kind === 'terraform' ? { redirectUrl: TERRAFORM_REDIRECT } : {};
  }

  override async deny(publicId: string): Promise<void> {
    this.calls.push({ op: 'deny', publicId });
    this.fail();
    this.logins.set(publicId, { ...this.decidable(publicId), status: 'denied', decidedBy: this.approver });
  }

  private decidable(publicId: string): CliLogin {
    const login = this.logins.get(publicId);
    if (!login) throw loginGone();
    if (login.status !== 'pending') {
      throw cliLoginProblem(409, 'conflict', `This command-line login was decided already (${login.status}); a decision is final.`);
    }
    return login;
  }
}

export function provideCliLoginFakes(): Provider[] {
  return [{ provide: CliLoginApi, useClass: FakeCliLoginApi }];
}
