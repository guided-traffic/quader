/**
 * What stands in place of a list the application does not hold (`Page.leftOut`): a Bastion's catalogue leaves a list out that is above the
 * bound of a document (bastion.md R-BAS-104), while it holds what the list names. An empty list would say that there is nothing.
 */
export function listLeftOutText(what: 'versions' | 'images' | 'commits' | 'files'): string {
  switch (what) {
    case 'versions':
      return $localize`:@@list.left-out.versions:The list of versions does not fit this Bastion's catalogue. The main installation shows it.`;
    case 'images':
      return $localize`:@@list.left-out.images:The list of images does not fit this Bastion's catalogue. The main installation shows it.`;
    case 'commits':
      return $localize`:@@list.left-out.commits:The list of commits does not fit this Bastion's catalogue. The main installation shows it.`;
    case 'files':
      return $localize`:@@list.left-out.files:The list of files in this folder does not fit this Bastion's catalogue. The main installation shows it.`;
  }
}
