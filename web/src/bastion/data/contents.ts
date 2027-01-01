import type { ContentsQuery, PackageVersionContents } from '../../app/api/packages-api';
import { withoutDirectionMarks } from '../../app/shared/direction-marks';
import { textFold } from '../../app/shared/text-fold';

/** The files the main installation answers a read without a `limit` (formats/debian.md R-DEB-039). */
const PAGE = 200;

/**
 * A Debian version's contents as the main installation answers `query`, from the catalogue's document, which holds the whole kept list
 * of the files of one package file (bastion.md Q-BAS-151330): the filter on the path as it is shown, folded as the server folds it, the
 * page of the files that match, the changelog and the copyright file unless the query leaves them out, and the one architecture the
 * document is about.
 */
export function narrowContents(held: PackageVersionContents, query: ContentsQuery): PackageVersionContents {
  const answer: PackageVersionContents = { ...held, architectures: [held.architecture] };
  if (query.texts === false) {
    delete answer.changelog;
    delete answer.copyright;
  }
  if (!held.files) return answer;
  const q = textFold(withoutDirectionMarks(query.q ?? '').trim());
  const matching = q === '' ? held.files.items : held.files.items.filter((f) => textFold(f.path).includes(q));
  const offset = query.offset ?? 0;
  const items = matching.slice(offset, offset + (query.limit ?? PAGE));
  answer.files = { ...held.files, matched: q === '' ? held.files.kept : matching.length, offset, items };
  return answer;
}
