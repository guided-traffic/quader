import { PageHeader } from '../../shared/ui/page-header';
import { Component, computed, inject, signal } from '@angular/core';
import { IdentityApi, User } from '../../api/identity-api';
import { ApiError } from '../../api/problem';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { shownUserName } from '../../shared/access/local-administrator';
import { Disclosure } from '../../shared/ui/disclosure';
import { asApiError } from '../../shared/paged-resource';
import { ErrorNotice } from '../../shared/error-notice';
import { AvatarStore } from '../../core/avatar-store';
import type { PictureAccess } from '../../api/pictures-api';
import { PictureCard } from '../../shared/picture/picture-card';
import { PictureSubject } from '../../shared/picture/picture-subject';
import { QuaderAvatar } from '../../shared/ui/avatar';
import { Loading } from '../../shared/ui/loading';
import { TimePipe } from '../../shared/time-pipe';

/**
 * Profile (R-UI-029, R-AUTH-017), the first page of the user settings: identity as the identity provider delivered it (read-only
 * fields), the avatar, then the quiet sections of the page (Q-UI-333): the groups with their source and the system roles of the
 * caller. There is no password, no unlock and no editable email or display name: users have no password in Quader and both
 * attributes are replaced at every login. A missing group claim is a notice, not a dialog (R-AUTH-008). The preferences are a page of
 * their own (`preferences.ts`).
 */
@Component({
  selector: 'quader-profile',
  imports: [Loading, TimePipe, Disclosure, ErrorNotice, PageHeader, PictureCard, QuaderAvatar, TextField],
  templateUrl: './profile.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .public-avatar {
      max-inline-size: var(--quader-settings-measure);
      margin-block-end: var(--quader-space-5);
      h2 {
        margin-block: 0 var(--quader-space-2);
      }
    }
    .picture {
      inline-size: 6rem;
      block-size: 6rem;
      border-radius: 50%;
      background: var(--quader-surface-variant);
    }
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    .row {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      gap: var(--quader-space-6);
    }
    @media (max-width: 40rem) {
      .row {
        grid-template-columns: minmax(0, 1fr);
      }
    }
  `,
})
export class Profile {
  protected readonly heading = $localize`:@@profile.heading:Profile`;
  private readonly identity = inject(IdentityApi);
  protected readonly avatars = inject(AvatarStore);
  protected readonly session = inject(SessionStore);

  protected readonly avatarSubject: PictureSubject = { kind: 'user' };
  protected readonly avatarAccess: PictureAccess = {
    read: () => this.identity.ownAvatar(),
    source: () => this.identity.ownAvatarSource(),
    set: (image, cut) => this.identity.setAvatar(image, cut),
    recut: (cut, etag) => this.identity.recutAvatar(cut, etag),
    remove: () => this.identity.removeAvatar(),
  };

  protected readonly user = signal<User | null>(null);
  /** The local administrator's name in the screen's language (R-AUTH-014). */
  protected readonly shownName = shownUserName;
  protected readonly loadError = signal<ApiError | null>(null);
  /** A read of the page runs. */
  protected readonly loading = signal(true);
  /** Nothing of the page is read yet: the whole page loads (R-UI-252). */
  protected readonly pageLoading = computed(() => this.loading() && this.user() === null);

  protected readonly roles = computed(() => this.session.me()?.roles ?? []);

  constructor() {
    void this.load();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      const me = await this.identity.me();
      this.loadError.set(null);
      this.user.set(me);
      this.avatars.set(me.avatarUrl);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
    this.loading.set(false);
  }
}
