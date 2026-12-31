import { Injectable, inject } from '@angular/core';
import { FileLinksApi } from '../../api/file-links-api';
import { PagedList } from '../../api/pagination';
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
  private readonly api = inject(FileLinksApi);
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

  /**
   * Whether the repository has a link the reader may manage, which decides the section **Shared links** of its page (Q-UI-104530): asked
   * for one link, and only for a reader who may manage any.
   */
  async anyLink(repository: string): Promise<boolean> {
    if (!(await this.mayLink(repository))) return false;
    // An empty page with a cursor is read on, a few times (READ_ON_REQUESTS); a cursor left then says that more links follow.
    const one = new PagedList((cursor, limit) => this.api.list(repository, null, cursor, limit), (l) => l.id, 1);
    return (await one.loadMore()).length > 0 || one.hasMore;
  }
}
