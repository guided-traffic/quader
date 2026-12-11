import { Provider, inject } from '@angular/core';
import { RemoteDownloadsApi, downloadActive } from '../../api/remote-downloads-api';
import { MODEL_DOWNLOADING } from '../../views/acts';

/**
 * Whether a background download of the model waits or runs in one of the repositories that hold it (formats/huggingface.md R-HF-014,
 * R-UI-213): one row of each repository's queue filtered by the name, whose running and waiting rows come first. A refusal (a reader
 * who may not read the queue, a repository that is no remote) or a failure is none: the page then reads at its idle cadence.
 */
export async function modelDownloading(api: RemoteDownloadsApi, repositories: readonly string[], name: string): Promise<boolean> {
  const answers = await Promise.all(
    repositories.map((r) =>
      api.list(r, { name }, null, 1).then(
        (page) => page.items.some((row) => downloadActive(row.state)),
        () => false,
      ),
    ),
  );
  return answers.some(Boolean);
}

/** The main installation's read of a model's background downloads, for the views that show a model (`MODEL_DOWNLOADING`). */
export function modelDownloads(): Provider {
  return {
    provide: MODEL_DOWNLOADING,
    useFactory: () => {
      const api = inject(RemoteDownloadsApi);
      return (repositories: readonly string[], name: string) => modelDownloading(api, repositories, name);
    },
  };
}
