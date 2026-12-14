import { Provider, inject } from '@angular/core';
import { collectAll } from '../../api/pagination';
import { RemoteDownloadsApi, downloadActive } from '../../api/remote-downloads-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { noneOnRefusal } from '../../shared/none-on-refusal';
import { MODEL_DOWNLOADING } from '../../views/acts';

/**
 * Whether a background download of the model waits or runs in one of the remote repositories that hold it (formats/huggingface.md
 * R-HF-014, R-UI-213): one row of each remote's queue filtered by the name, whose running and waiting rows come first. A local or virtual
 * repository has no queue and is not asked (`remotes`). A refusal (a reader who may not read the queue) or a failure is none: the page
 * then reads at its idle cadence.
 */
export async function modelDownloading(api: RemoteDownloadsApi, remotes: readonly string[], name: string): Promise<boolean> {
  const answers = await Promise.all(
    remotes.map((r) =>
      api.list(r, { name }, null, 1).then(
        (page) => page.items.some((row) => downloadActive(row.state)),
        () => false,
      ),
    ),
  );
  return answers.some(Boolean);
}

/**
 * The remote repositories among `repositories`, in their order, by the list of the named repositories (R-API-063, 50 names a request).
 * A refused list names none.
 */
export async function remotesAmong(repos: RepositoriesApi, repositories: readonly string[]): Promise<readonly string[]> {
  const found = new Set<string>();
  for (let i = 0; i < repositories.length; i += 50) {
    const rows = await noneOnRefusal(collectAll(repos.list({ name: repositories.slice(i, i + 50), class: 'remote' })));
    for (const r of rows ?? []) found.add(`${r.project}/${r.key}`);
  }
  return repositories.filter((r) => found.has(r));
}

/**
 * The main installation's read of a model's background downloads, for the views that show a model (`MODEL_DOWNLOADING`). The remotes are
 * read once per set of repositories: a repository's class does not change while the page is seen; a failed read is read again by the next
 * call.
 */
export function modelDownloads(): Provider {
  return {
    provide: MODEL_DOWNLOADING,
    useFactory: () => {
      const api = inject(RemoteDownloadsApi);
      const repos = inject(RepositoriesApi);
      let last: { readonly key: string; readonly remotes: Promise<readonly string[]> } | null = null;
      return async (repositories: readonly string[], name: string) => {
        const key = repositories.join('\n');
        if (last?.key !== key) {
          const remotes = repositories.length === 0 ? Promise.resolve([]) : remotesAmong(repos, repositories);
          const entry = { key, remotes };
          last = entry;
          remotes.catch(() => {
            if (last === entry) last = null;
          });
        }
        return modelDownloading(api, await last.remotes, name);
      };
    },
  };
}
