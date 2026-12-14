import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { seg } from './query';
import { Schema } from './types';

/** A command-line login as its approval page shows it (identity-and-authentication.md R-AUTH-034 step 2, R-AUTH-036). */
export type CliLogin = Schema<'CliLogin'>;
/** What the approver narrows: a scope, a shorter lifetime, a declined self-rotation; a member left out keeps the offer. */
export type CliLoginApproval = Schema<'CliLoginApproval'>;
/** The answer of an approval: a Terraform login's loopback address with its code, which the page opens (Q-API-567). */
export type CliLoginApproved = Schema<'CliLoginApproved'>;

/**
 * The approval API of the command-line login (R-AUTH-034, R-AUTH-036): the record by the public ID of npm's `loginUrl`, of a
 * verified user code or of Terraform's authorization request, the device page's lookup of a typed code, and the two final decisions. Every call takes a UI session; the
 * decisions need a recent sign-in (R-API-007).
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCliLoginApi) })
export abstract class CliLoginApi {
  abstract record(publicId: string): Promise<CliLogin>;
  /** The pending device login of a typed user code, with the new public ID the page addresses it by (Q-AUTH-642). */
  abstract verify(userCode: string): Promise<CliLogin>;
  abstract approve(publicId: string, approval: CliLoginApproval): Promise<CliLoginApproved>;
  abstract deny(publicId: string): Promise<void>;
}

@Injectable()
export class HttpCliLoginApi extends CliLoginApi {
  private readonly client = inject(ApiClient);

  override async record(publicId: string): Promise<CliLogin> {
    return (await this.client.getJson<CliLogin>(`/api/v1/auth/cli-logins/${seg(publicId)}`)).body;
  }

  override async verify(userCode: string): Promise<CliLogin> {
    return (await this.client.post<CliLogin>('/api/v1/auth/device/verify', { userCode })).body;
  }

  override async approve(publicId: string, approval: CliLoginApproval): Promise<CliLoginApproved> {
    return (await this.client.post<CliLoginApproved>(`/api/v1/auth/cli-logins/${seg(publicId)}/approve`, approval)).body;
  }

  override async deny(publicId: string): Promise<void> {
    await this.client.post(`/api/v1/auth/cli-logins/${seg(publicId)}/deny`);
  }
}
