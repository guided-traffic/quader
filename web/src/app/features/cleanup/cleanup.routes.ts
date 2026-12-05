import { Routes } from '@angular/router';
import { unsavedChangesGuard } from '../../shared/unsaved-guard';

const loadEditor = (): Promise<typeof import('./cleanup-rule-editor').CleanupRuleEditor> =>
  import('./cleanup-rule-editor').then((m) => m.CleanupRuleEditor);
const loadRule = (): Promise<typeof import('./cleanup-rule-page').CleanupRulePage> =>
  import('./cleanup-rule-page').then((m) => m.CleanupRulePage);

/**
 * A repository's cleanup rules below `…/repositories/{key}/cleanup` (storage.md R-STOR-037): the editor of a new rule, a rule's page and
 * its editor. The list is the repository's tab **Cleanup** itself. `new` precedes `:rule`.
 */
export const REPOSITORY_CLEANUP_ROUTES: Routes = [
  {
    path: 'new',
    title: $localize`:@@route.cleanup.new.title:New cleanup rule`,
    loadComponent: loadEditor,
    canDeactivate: [unsavedChangesGuard],
  },
  {
    path: ':rule',
    title: (route) => route.paramMap.get('rule') ?? '',
    loadComponent: loadRule,
  },
  {
    path: ':rule/edit',
    title: $localize`:@@route.cleanup.edit.title:Edit cleanup rule`,
    loadComponent: loadEditor,
    canDeactivate: [unsavedChangesGuard],
  },
];

/** **Cleanup rules** of the admin area (storage.md R-STOR-037): the instance-wide rules and every run, a rule's page and its editor. */
export const ADMIN_CLEANUP_ROUTES: Routes = [
  {
    path: '',
    title: $localize`:@@route.cleanup.admin.title:Cleanup rules`,
    loadComponent: () => import('./cleanup-admin').then((m) => m.CleanupAdmin),
  },
  ...REPOSITORY_CLEANUP_ROUTES,
];
