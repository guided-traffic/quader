import type { WorkerLoad, WorkerQueue } from '../../api/system-api';
import { formatCount } from '../../shared/format-count';
import { speedText } from '../../shared/upstream-downloads/download-words';
import { Figure } from '../../shared/ui/figure';

/** The queues of the long-running work (architecture.md R-ARCH-016). */
export type LongQueue = WorkerQueue['queue'];

/** A kind of long-running work in a person's words (Q-UI-2527): its name and what it is. */
export function queueWords(q: LongQueue): { readonly name: string; readonly what: string } {
  switch (q) {
    case 'downloads':
      return {
        name: $localize`:@@system.workers.downloads:Downloads`,
        what: $localize`:@@system.workers.downloads.what:Files fetched before a client asks for them, and the index of a remote`,
      };
    case 'mirror':
      return {
        name: $localize`:@@system.workers.mirror:Mirror passes`,
        what: $localize`:@@system.workers.mirror.what:Bringing a mirrored remote up to date`,
      };
    case 'index':
      return {
        name: $localize`:@@system.workers.index:Indexes`,
        what: $localize`:@@system.workers.index.what:Reading and writing the package lists of a repository`,
      };
    case 'contents':
      return {
        name: $localize`:@@system.workers.contents:Package contents`,
        what: $localize`:@@system.workers.contents.what:Reading the file list and the changelog of a stored package`,
      };
  }
}

/** Whether a worker works or work waits: the section is then read every few seconds (R-UI-213). */
export function works(l: WorkerLoad | undefined): boolean {
  return !!l && (l.queues.some((q) => q.busy > 0 || q.waiting > 0) || l.workers.some((w) => w.bytesPerSecond > 0));
}

/** What runs of a kind on every worker together (R-UI-300, Q-UI-2528). */
export function runningFigure(q: WorkerQueue): Figure {
  const text = formatCount(q.busy);
  return { text, tip: $localize`:@@system.workers.tip.running:Running now on all workers together:\u00a0${text}:count:` };
}

/** What waits for a free place. */
export function waitingFigure(q: WorkerQueue): Figure {
  const text = formatCount(q.waiting);
  return {
    text,
    tip: $localize`:@@system.workers.tip.waiting:Waiting until a worker is free:\u00a0${text}:count:. Not counted: work that is planned for later, and downloads that wait for their remote.`,
  };
}

/** The speed of all of a worker's downloads together. */
export function speedFigure(w: WorkerLoad['workers'][number]): Figure {
  const text = speedText(w.bytesPerSecond);
  return {
    text,
    tip: $localize`:@@system.workers.tip.speed:What this worker downloads from upstreams, all its downloads together, over the last 10\u00a0seconds: ${text}:speed:. The lists and indexes it reads are not counted.`,
  };
}

/** The busy places of a worker against those it may use: "3 of 4"; after a lower number was chosen more may run than it allows. */
export function busyFigure(s: WorkerLoad['workers'][number]['queues'][number]): Figure {
  const busy = formatCount(s.busy);
  const slots = formatCount(s.slots);
  return {
    text: $localize`:@@system.workers.busy:${busy}:busy: of ${slots}:slots:`,
    tip:
      s.busy > s.slots
        ? $localize`:@@system.workers.tip.above:Running now: ${busy}:busy:. Only ${slots}:slots: may run at once since the number was lowered, so nothing new starts until fewer run.`
        : $localize`:@@system.workers.tip.busy:Running now: ${busy}:busy:. This worker does at most ${slots}:slots: at once.`,
  };
}
