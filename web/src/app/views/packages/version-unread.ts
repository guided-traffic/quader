import { Component, computed, input } from '@angular/core';
import { PackageVersion } from '../../api/packages-api';
import { fileTitle } from '../../shared/blob-name';
import { Unread, UnreadNote } from './unread-note';

/**
 * The note of a version with a file Quader could not read (R-UI-221, storage.md Q-STOR-2210), once per version: what is missing on its
 * page, that the file is still served, and that no copy takes it; each file with its code under Technical details. Nothing for a version
 * whose files were all read.
 */
@Component({
  selector: 'quader-version-unread',
  imports: [UnreadNote],
  template: `
    @if (unread(); as u) {
      <quader-unread-note [unread]="u">
        @if (files().length === 1) {
          <ng-container i18n="@@pkg.unread.file"
            >Quader could not read this version's file, so what stands only in it is missing here, such as the README or the dependencies. The file is still served, but it cannot be copied to another repository.</ng-container
          >
        } @else if (u.length === 1) {
          <ng-container i18n="@@pkg.unread.one-of"
            >Quader could not read one of this version's {{ files().length }}&nbsp;files, so what stands only in it is missing here. It is still served, but the version cannot be copied to another repository.</ng-container
          >
        } @else {
          <ng-container i18n="@@pkg.unread.some-of"
            >Quader could not read {{ u.length }} of this version's {{ files().length }}&nbsp;files, so what stands only in them is missing here. They are still served, but the version cannot be copied to another repository.</ng-container
          >
        }
      </quader-unread-note>
    }
  `,
})
export class VersionUnread {
  readonly files = input.required<PackageVersion['files']>();
  protected readonly unread = computed((): readonly Unread[] | null => {
    const marked = this.files().flatMap((f) => (f.unread ? [{ file: fileTitle(f.path, f.label), code: f.unread }] : []));
    return marked.length > 0 ? marked : null;
  });
}
