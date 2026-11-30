import { Injectable, signal } from '@angular/core';

/**
 * Whether the session of this tab ended during use and no load of the session has followed (R-UI-004): `SessionStore` sets it, the
 * shell shows the calm line in place of the screen, the views' automatic refresh pauses (`live`), and a notice says nothing of a read
 * that answered so (`ErrorNotice`). A holder of its own, so that the Bastion's views, which share the last two and have no session,
 * never load the session's store.
 */
@Injectable({ providedIn: 'root' })
export class SessionEnd {
  readonly ended = signal(false);
}
