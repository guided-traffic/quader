import { Injectable, inject } from '@angular/core';
import { SessionStore } from '../../core/session-store';

/** How long an answer is kept: the session's checks keep theirs as long (R-UI-005). */
const KEPT_MS = 60_000;

/**
 * Whether the reader may manage the links of a repository's files (R-UI-278, R-API-088): `deploy` on the repository, asked once per
 * repository however many rows offer **Share by link**, and kept for a minute. A visitor without a session asks nothing (R-UI-224). The
 * server decides `deploy` on the file's path when a link is created; a path the repository's patterns keep from the reader is refused
 * there, with the server's words.
 */
@Injectable({ providedIn: 'root' })
export class FileLinkReach {
  private readonly session = inject(SessionStore);
  private readonly asked = new Map<string, { readonly at: number; readonly answer: Promise<boolean> }>();

  mayLink(repository: string): Promise<boolean> {
    const now = Date.now();
    const kept = this.asked.get(repository);
    if (kept && now - kept.at < KEPT_MS) return kept.answer;
    const answer = this.session
      .check([{ repository, action: 'deploy' }])
      .then(([allowed]) => allowed === true)
      .catch(() => false);
    this.asked.set(repository, { at: now, answer });
    return answer;
  }
}
