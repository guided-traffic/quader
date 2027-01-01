import { Routes } from '@angular/router';
import { unsavedChangesGuard } from '../../shared/unsaved-guard';
import { filesMatcher, filesTitle } from './files-matchers';
import { newRepositoryTitle } from './repository-create';
import { newSetTitle } from './repository-set-model';

const loadContent = (): Promise<typeof import('./content/repository-content').RepositoryContent> =>
  import('./content/repository-content').then((m) => m.RepositoryContent);

/**
 * The format chooser, the form of a repository set and the creation form of a format below `new` (R-UI-080, R-UI-023): the trail
 * reads "New repository" and then the form's own title, "New npm repository set" or "New OCI (Docker) repository".
 */
const NEW_REPOSITORY_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () => import('./repository-format-chooser').then((m) => m.RepositoryFormatChooser),
  },
  {
    path: ':format/set',
    title: newSetTitle,
    loadComponent: () => import('./repository-set-create').then((m) => m.RepositorySetCreate),
    canDeactivate: [unsavedChangesGuard],
  },
  {
    path: ':format',
    title: newRepositoryTitle,
    loadComponent: () => import('./repository-create').then((m) => m.RepositoryCreate),
    canDeactivate: [unsavedChangesGuard],
  },
];

/**
 * R-UI-020: the repositories the caller can see in every project, each row naming its project, mounted at `/repositories` under
 * Your work (Q-UI-1040). A repository is created in its project and has its screens there (`PROJECT_REPOSITORIES_ROUTES`,
 * R-REPO-002, Q-UI-129): this list has no `new`.
 */
export const REPOSITORIES_ROUTES: Routes = [
  {
    path: '',
    title: $localize`:@@route.repositories.title:Repositories`,
    loadComponent: () => import('./repository-list').then((m) => m.RepositoryList),
  },
];

/**
 * The repositories of one project, mounted at `/projects/:project/repositories` (Q-UI-129): the list, the format chooser and the
 * creation form with the project given, a repository's content (R-UI-052), its folders and files (R-UI-010, ADR-203) and its
 * settings (R-UI-087). `new` precedes `:key`.
 */
export const PROJECT_REPOSITORIES_ROUTES: Routes = [
  {
    path: '',
    title: $localize`:@@route.repositories.title:Repositories`,
    loadComponent: () => import('./repository-list').then((m) => m.RepositoryList),
  },
  {
    path: 'new',
    title: $localize`:@@route.repositories.new.title:New repository`,
    children: NEW_REPOSITORY_ROUTES,
  },
  {
    path: ':key',
    title: $localize`:@@route.repositories.detail.title:Repository`,
    children: [
      {
        path: '',
        pathMatch: 'full',
        // The page is named after the repository, as its heading is; the breadcrumb step comes from the parent route.
        title: (route) => route.paramMap.get('key') ?? '',
        loadComponent: loadContent,
      },
      {
        // A folder or a file: the same page. The breadcrumb ends at the repository; the page's path shows the folders (Q-UI-510).
        matcher: filesMatcher,
        title: filesTitle,
        data: { belowTrail: true },
        loadComponent: loadContent,
      },
      {
        // The tab Downloads of a remote repository (remote-curation.md R-CUR-018, Q-CUR-1): the same page with the queue under its
        // tab strip; the filters are query parameters. A local or virtual repository's address leads to its content.
        path: 'downloads',
        title: $localize`:@@route.repositories.downloads.title:Downloads`,
        data: { tab: 'downloads' },
        loadComponent: loadContent,
      },
      {
        // The tab Upstream of a remote repository (remote-curation.md R-CUR-018): the same page with the upstream catalogue under its
        // tab strip; the search, the package looked up and the level are query parameters. A local or virtual repository's address
        // leads to its content.
        path: 'upstream',
        title: $localize`:@@route.repositories.upstream.title:Upstream`,
        data: { tab: 'upstream' },
        loadComponent: loadContent,
      },
      {
        // The tab Cleanup of a local or remote repository (storage.md R-STOR-037, the owner's #82): its cleanup rules, their scheduled
        // deletions and runs, for holders of manage. A repository without the tab for its reader leads to its content.
        path: 'cleanup',
        children: [
          {
            path: '',
            pathMatch: 'full',
            title: $localize`:@@route.repositories.cleanup.title:Cleanup`,
            data: { tab: 'cleanup' },
            loadComponent: loadContent,
          },
          { path: '', loadChildren: () => import('../cleanup/cleanup.routes').then((m) => m.REPOSITORY_CLEANUP_ROUTES) },
        ],
      },
      {
        // The tab Details of every repository (R-UI-052, Q-UI-1067), the last of the strip: the same page with the further addresses,
        // the upstream and the members. A repository that has none for its reader leads to its content.
        path: 'details',
        title: $localize`:@@route.repositories.details.title:Details`,
        data: { tab: 'details' },
        loadComponent: loadContent,
      },
      {
        // Set up client (R-UI-120): the snippets and the guide of this repository; the client is a query parameter.
        path: 'setup',
        title: $localize`:@@route.setup.title:Set up client`,
        loadComponent: () => import('../setup/client-setup').then((m) => m.ClientSetupPage),
      },
      {
        // The trash can of the repository (R-UI-014, Q-UI-516): its deletions, restored or deleted permanently; the path filter is a
        // query parameter. Below it the files of one deletion (Q-UI-2091), named in the trail by the deletion, not by its id.
        path: 'trash',
        title: $localize`:@@route.repositories.trash.title:Trash can`,
        children: [
          {
            path: '',
            pathMatch: 'full',
            loadComponent: () => import('./trash/repository-trash').then((m) => m.RepositoryTrash),
          },
          {
            path: ':operation',
            title: $localize`:@@route.repositories.trash.deletion.title:Deleted files`,
            loadComponent: () => import('./trash/trash-deletion').then((m) => m.TrashDeletion),
          },
        ],
      },
      {
        path: 'settings',
        title: $localize`:@@route.repositories.settings.title:Settings`,
        loadComponent: () => import('./repository-detail').then((m) => m.RepositoryDetail),
        canDeactivate: [unsavedChangesGuard],
      },
      {
        // Every name a first publish claimed (R-UI-087, Q-UI-143400), reached from the section Names of the settings.
        path: 'names',
        title: $localize`:@@route.repositories.names.title:Claimed names`,
        loadComponent: () => import('./repository-automatic-names').then((m) => m.RepositoryAutomaticNames),
      },
      {
        // A service account of the repository (R-AUTH-046, R-UI-181): the page of every service account, with the repository.
        path: 'service-accounts/:name',
        title: $localize`:@@route.service-accounts.detail.title:Service account`,
        loadComponent: () => import('../service-accounts/service-account-detail').then((m) => m.ServiceAccountDetail),
      },
    ],
  },
];
