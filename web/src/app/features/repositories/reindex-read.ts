import { DestroyRef, Signal, computed, effect, inject, signal, untracked } from '@angular/core';
import { IndexStateApi } from '../../api/index-state-api';
import { Job, jobActive } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { asApiError } from '../../shared/paged-resource';

export interface ReindexReadOptions {
  /** The qualified name of the repository whose reindex is read; undefined reads nothing (no reindex of its format, no `manage`). */
  readonly ref: () => string | undefined;
  /** Whether a section that shows the reindex is open: closed, the reindex is read again only while one waits or runs. */
  readonly open: () => boolean;
  /** The wait between two reads while a reindex waits or runs. */
  readonly fastMs?: number;
  /** A reindex this page saw waiting or running has ended. */
  readonly ended?: (job: Job) => void;
}

/** The repository's newest reindex as the page reads it once for every panel that shows it. */
export interface ReindexRead {
  /**
   * Whether the server answered `GET …/reindex`: undefined until the first answer, false where it refused the read (`400` or
   * `405 not_applicable`, `403`), which is the answer that nothing is offered, not an error (Q-UI-2405).
   */
  readonly answered: Signal<boolean | undefined>;
  /** A failure of the read other than a refusal: the panel stands and its notice says it, until an answer replaces it (R-UI-216). */
  readonly failure: Signal<ApiError | null>;
  /** Whether a panel stands: the server answered, or the read failed for a reason that is not a refusal. */
  readonly offered: Signal<boolean>;
  /** The newest reindex as last read; null when none is kept. */
  readonly latest: Signal<Job | null>;
  /** The newest reindex waits or runs. */
  readonly running: Signal<boolean>;
  /** The reindex this page saw waiting or running, or followed after its own request: a panel keeps it shown when it ends. */
  readonly watched: Signal<string | null>;
  /** The read again, in place: a notice's Retry, and after a save, which can change the server's answer (R-GEMS-020). */
  load(): Promise<void>;
  /** Follows the reindex a request of this page queued or met, read at once. */
  follow(id: string): Promise<void>;
}

/** A refusal of the read is the answer that the repository has no reindex to offer to this caller (R-REPO-016, Q-UI-2405). */
function refused(e: ApiError): boolean {
  return e.code === 'not_applicable' || e.status === 403;
}

/**
 * The one read of a repository's newest reindex (`GET …/reindex`, R-REPO-016) that the repository page shares between the panels that
 * show it, the rebuild of **Indexes** (R-UI-291) and npm's and NuGet's **Package metadata** (R-NPM-035, R-NUGET-025), so that opening the
 * page asks the server once (Q-UI-2408). Its answer decides whether a panel stands (Q-UI-2405, Q-UI-2407). It is read again while it is
 * seen (R-UI-213): every few seconds while a reindex waits or runs, whether a section is open or not, every half minute while none does
 * and a section that shows it is open, at once when such a section opens (unless its last answer is a few seconds old), and never while
 * every such section is closed and nothing runs.
 * Call it in an injection context; it ends with the page.
 */
export function reindexRead(options: ReindexReadOptions): ReindexRead {
  const api = inject(IndexStateApi);
  const fastMs = options.fastMs ?? LIVE_FAST_MS;
  const answered = signal<boolean | undefined>(undefined);
  const failure = signal<ApiError | null>(null);
  const latest = signal<Job | null>(null);
  const watched = signal<string | null>(null);
  const running = computed(() => {
    const j = latest();
    return j !== null && jobActive(j.state);
  });
  let ref: string | undefined;
  let generation = 0;
  /** When the last answer came, so that a section opened at once after it asks nothing more. */
  let answeredAt = 0;

  /** Reads the newest reindex; a failure is thrown, so a live read waits longer and keeps what is shown. */
  const read = async (run: number): Promise<void> => {
    if (ref === undefined) return;
    const job = await api.latestReindex(ref);
    if (run !== generation) return;
    const before = latest();
    answeredAt = Date.now();
    failure.set(null);
    answered.set(true);
    latest.set(job);
    if (job && jobActive(job.state)) watched.set(job.id);
    if (before && jobActive(before.state) && job && job.id === before.id && !jobActive(job.state)) options.ended?.(job);
  };

  const load = async (): Promise<void> => {
    if (ref === undefined) return;
    const run = ++generation;
    try {
      await read(run);
    } catch (e) {
      if (run !== generation) return;
      const error = asApiError(e);
      if (refused(error)) {
        answered.set(false);
        failure.set(null);
        latest.set(null);
      } else failure.set(error);
    }
  };

  const refresh = live({
    reload: async () => {
      if (answered() === true) await read(generation);
    },
    every: () => (answered() !== true ? null : running() ? fastMs : options.open() ? LIVE_SLOW_MS : null),
  });

  effect(() => {
    const next = options.ref();
    untracked(() => {
      if (next === ref) return;
      ref = next;
      generation++;
      answered.set(undefined);
      failure.set(null);
      latest.set(null);
      watched.set(null);
      void load();
    });
  });
  // A section that opens shows the reindex as it is now: one started elsewhere while every section was closed was not read. An answer of
  // the last few seconds is now: the page's first read stands for a section opened as the page opens.
  let wasOpen: boolean | null = null;
  effect(() => {
    const open = options.open();
    untracked(() => {
      if (open && wasOpen === false && answered() === true && Date.now() - answeredAt >= fastMs) void refresh.now();
      wasOpen = open;
    });
  });
  inject(DestroyRef).onDestroy(() => generation++);

  return {
    answered: answered.asReadonly(),
    failure: failure.asReadonly(),
    offered: computed(() => answered() === true || failure() !== null),
    latest: latest.asReadonly(),
    running,
    watched: watched.asReadonly(),
    load,
    follow: async (id: string) => {
      watched.set(id);
      // After a failed first read the live reads wait for an answer: the request's own read is that first read again.
      await (answered() === true ? refresh.now() : load());
    },
  };
}
