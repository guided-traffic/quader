import type { ResourceRef } from '@angular/core';
import type { FormatDescriptor } from '../../../api/repositories-api';
import { valueOf } from '../../../shared/paged-resource';
import { typedName } from '../../../shared/sentence';

/**
 * What stands where a format's upload would, on a host that does not take it (R-EP-005, Q-EP-25990): the sentence that names the hosts
 * of the installation that do, to publish through with a client; without one, whom to ask. null where the host takes the upload and
 * for a format without one; undefined until the formats are read, where neither the sentence nor the act stands. A read that failed
 * answers null: the act stays, and the server decides. The screen itself uploads to the host it was opened on and to no other, so the
 * sentence takes the act's place instead of standing beside it. The hosts are marked as names (`quader-sentence`).
 */
export function uploadElsewhere(
  formats: ResourceRef<readonly FormatDescriptor[] | undefined>,
  format: string | undefined,
  locale: string,
): string | null | undefined {
  const read = valueOf(formats);
  if (!read && formats.status() !== 'error') return undefined;
  const upload = read?.find((f) => f.name === format)?.screenUpload;
  if (!upload || upload.served) return null;
  if (upload.hosts.length === 0) {
    return $localize`:@@repo.content.upload-nowhere:This host takes no uploads. Ask an administrator which host does.`;
  }
  const hosts = new Intl.ListFormat(locale, { type: 'disjunction' }).format(upload.hosts.map(typedName));
  return $localize`:@@repo.content.upload-elsewhere:This host takes no uploads. Publish with a client through ${hosts}:hosts:.`;
}
