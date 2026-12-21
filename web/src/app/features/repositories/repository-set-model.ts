import { inject } from '@angular/core';
import { ActivatedRouteSnapshot, ResolveFn } from '@angular/router';
import { FieldProblem } from '../../api/problem';
import { FormatDescriptor, RepositoriesApi, RepositoryClass } from '../../api/repositories-api';
import { formatModifier } from '../../core/format-names';

/*
 * A repository set (R-REPO-015, R-UI-023): a local, a remote and a virtual repository over both, of one format, created by one
 * quick setup. What the chooser and the set's form share, without the form's component.
 */

/** The parts of a set in the order the request names them. */
export const SET_PARTS = ['local', 'remote', 'virtual'] as const satisfies readonly RepositoryClass[];
export type SetPart = (typeof SET_PARTS)[number];

/** Whether a format forms a set: it has local, remote and virtual repositories and is not the installation's own. */
export function formsSet(format: FormatDescriptor | null | undefined): boolean {
  return !!format && !format.systemOnly && SET_PARTS.every((c) => format.classes.includes(c));
}

/** "New npm repository set" (R-UI-023): the title names the format. */
export function newSetHeading(format: FormatDescriptor): string {
  return $localize`:@@repo.set.heading:New ${formatModifier(format.name, format.displayName ?? format.name)}:format: repository set`;
}

/** The title of the set's route; the chooser's title for a format that forms no set. */
export const newSetTitle: ResolveFn<string> = async (route: ActivatedRouteSnapshot) => {
  const name = route.paramMap.get('format') ?? '';
  let format: FormatDescriptor | undefined;
  try {
    format = (await inject(RepositoriesApi).formats()).find((f) => f.name === name);
  } catch {
    format = undefined;
  }
  return formsSet(format) ? newSetHeading(format!) : $localize`:@@route.repositories.new.title:New repository`;
};

/** The part a pointer of a quick setup's refusal names (`/remote/remote/url`), and the pointer inside that part (`/remote/url`). */
export function partOf(pointer: string): { readonly part: SetPart; readonly inner: string } | null {
  const part = SET_PARTS.find((p) => pointer === `/${p}` || pointer.startsWith(`/${p}/`));
  return part ? { part, inner: pointer.slice(part.length + 1) } : null;
}

/** The field errors of one part, their pointers inside the part, as the part's own form takes them. */
export function errorsOfPart(errors: ReadonlyMap<string, FieldProblem>, part: SetPart): ReadonlyMap<string, FieldProblem> {
  const out = new Map<string, FieldProblem>();
  for (const [pointer, problem] of errors) {
    const at = partOf(pointer);
    if (at?.part === part) out.set(at.inner, problem);
  }
  return out;
}

/** The id of a part's key field, in **Advanced settings**. */
export function keyFieldId(part: SetPart): string {
  return `f-set-${part}-key`;
}

/** "Key of the local repository". */
export function keyLabel(part: SetPart): string {
  switch (part) {
    case 'local':
      return $localize`:@@repo.set.key.local:Key of the local repository`;
    case 'remote':
      return $localize`:@@repo.set.key.remote:Key of the remote repository`;
    case 'virtual':
      return $localize`:@@repo.set.key.virtual:Key of the virtual repository`;
  }
}
