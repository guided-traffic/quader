import { DestroyRef, Injectable, inject, signal } from '@angular/core';
import { FileLink, FileLinksApi, RevealedFileLink } from '../../api/file-links-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { Confirm } from '../../shared/confirm-dialog';
import { asApiError } from '../../shared/paged-resource';
import { DESTINATIONS, RepositoryDestinations } from '../../views/packages/destinations';
import { LinkAddress, linkAddresses } from './file-link-model';

/** A live link with the addresses it works at: just created, or its creator's own shown again. */
export interface ShownLink {
  readonly link: RevealedFileLink;
  readonly addresses: readonly LinkAddress[];
  readonly created: boolean;
}

/**
 * The acts on the links of a list (R-UI-278), provided by the view that shows it: **Show link** on the caller's own live link and
 * **Revoke** on every live one after the product's confirmation (Q-UI-1866), with the link shown, the act that runs and its failure.
 */
@Injectable()
export class FileLinkActs {
  private readonly api = inject(FileLinksApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly destinationReads = inject(DESTINATIONS, { optional: true });

  /** The one link shown with its addresses. */
  readonly shown = signal<ShownLink | null>(null);
  readonly acting = signal<{ readonly id: string; readonly act: 'show' | 'revoke' } | null>(null);
  readonly failure = signal<ApiError | null>(null);
  private destinations: { readonly repository: string; readonly read: Promise<RepositoryDestinations | null> } | null = null;

  constructor() {
    // A revoke is asked from the link's row (R-AGENT-011).
    inject(AgentForms).registerOpener('revokeFileLink', () => rowConfirmation('link'), inject(DestroyRef));
  }

  /** The act that runs on the row of the link, for its button's stones. */
  actingOn(id: string): 'show' | 'revoke' | null {
    const a = this.acting();
    return a?.id === id ? a.act : null;
  }

  /** Shows the link with its addresses. */
  async present(repository: string, link: RevealedFileLink, created: boolean): Promise<void> {
    this.shown.set({ link, addresses: await this.addresses(repository, link), created });
  }

  async show(repository: string, l: FileLink): Promise<void> {
    this.acting.set({ id: l.id, act: 'show' });
    this.failure.set(null);
    try {
      await this.present(repository, await this.api.reveal(repository, l.id), false);
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.acting.set(null);
    }
  }

  /** Asks, revokes the link to the file `name`, and reads the list again with `reread`. */
  async revoke(repository: string, l: FileLink, name: string, reread: () => Promise<void>): Promise<void> {
    const ok = await this.confirm.ask({
      agentForm: 'revokeFileLink',
      title: $localize`:@@file-links.revoke.title:Revoke the link ${l.hint}:hint:…?`,
      lines: [
        $localize`:@@file-links.revoke.line:Whoever holds the link can no longer download ${name}:name:, here and through every Bastion within seconds. A revoked link cannot be used again; create a new one to share the file again.`,
      ],
      confirmLabel: $localize`:@@file-links.revoke.confirm:Revoke link`,
    });
    if (!ok) return;
    this.acting.set({ id: l.id, act: 'revoke' });
    this.failure.set(null);
    try {
      await this.api.revoke(repository, l.id);
      if (this.shown()?.link.id === l.id) this.shown.set(null);
      this.notifier.status($localize`:@@file-links.revoked-status:The link ${l.hint}:hint:… was revoked.`);
      await reread();
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.acting.set(null);
    }
  }

  /** The addresses of a live link: the repository's destinations are read once per view; a failed read leaves this installation's. */
  private async addresses(repository: string, link: RevealedFileLink): Promise<readonly LinkAddress[]> {
    if (this.destinations?.repository !== repository) {
      const read = this.destinationReads ? this.destinationReads.of(repository).catch(() => null) : Promise.resolve(null);
      this.destinations = { repository, read };
    }
    return linkAddresses(link, await this.destinations.read);
  }
}
