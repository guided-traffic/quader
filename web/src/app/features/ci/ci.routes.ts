import { Routes } from '@angular/router';
import { unsavedChangesGuard } from '../../shared/unsaved-guard';

/**
 * The CI identity screens of the administrators (R-UI-035, R-UI-036): the CI view with its tabs (R-UI-279), the
 * issuers and their mappings, and the provisioning pipelines (R-CI-040). The literal paths `new` and `provisioning` precede `:issuer`, whose children take the issuer from the path; the mapping editor
 * leaves with a question when it holds unsaved changes. The parent carries the title that gives the
 * breadcrumb its issuer step.
 */
export const CI_ROUTES: Routes = [
  {
    path: '',
    title: $localize`:@@route.ci.title:CI identity`,
    loadComponent: () => import('./ci-view').then((m) => m.CiView),
  },
  {
    path: 'new',
    title: $localize`:@@route.ci.new.title:New CI issuer`,
    loadComponent: () => import('./issuer-detail').then((m) => m.IssuerCreate),
  },
  // The pipelines that provision the installation (R-CI-040): a literal path before `:issuer`, as `new`.
  {
    path: 'provisioning',
    title: $localize`:@@route.ci.provisioning.title:Provisioning pipelines`,
    loadComponent: () => import('./provisioning-list').then((m) => m.ProvisioningList),
  },
  {
    path: ':issuer',
    title: $localize`:@@route.ci.issuer.title:CI issuer`,
    children: [
      { path: '', loadComponent: () => import('./issuer-detail').then((m) => m.IssuerDetail) },
      {
        path: 'test',
        title: $localize`:@@route.ci.test.title:Claim tester`,
        loadComponent: () => import('./claim-tester').then((m) => m.ClaimTester),
      },
      {
        path: 'mappings/new',
        title: $localize`:@@route.ci.mapping.new.title:New mapping`,
        canDeactivate: [unsavedChangesGuard],
        loadComponent: () => import('./mapping-editor').then((m) => m.MappingEditor),
      },
      {
        path: 'mappings/:mapping',
        title: $localize`:@@route.ci.mapping.title:Mapping`,
        canDeactivate: [unsavedChangesGuard],
        loadComponent: () => import('./mapping-editor').then((m) => m.MappingEditor),
      },
      // The delegations of the issuer's mappings (R-CI-023): the form of a new one and of one by its ID.
      {
        path: 'delegations/new',
        title: $localize`:@@route.ci.delegation.new.title:New delegation`,
        canDeactivate: [unsavedChangesGuard],
        loadComponent: () => import('./delegation-form').then((m) => m.DelegationForm),
      },
      {
        path: 'delegations/:delegation',
        // A resolved title: the trail's step names the page ("Delegation"), never the delegation's ID.
        title: () => $localize`:@@route.ci.delegation.title:Delegation`,
        canDeactivate: [unsavedChangesGuard],
        loadComponent: () => import('./delegation-form').then((m) => m.DelegationForm),
      },
    ],
  },
];

/**
 * The delegate's screens (R-CI-023, Q-UI-1860), mounted at `/ci` in the main area: its delegations and their mappings, the editor and
 * the claim tester of a delegation's tier. The issuer and the delegation travel in the query (`?issuer=&delegation=`), as a project's
 * issuer does (Q-UI-99): a step of the trail for either would be no page. `delegate` tells the shared screens that the routes are the
 * delegate's own.
 */
export const DELEGATE_CI_ROUTES: Routes = [
  {
    path: '',
    title: $localize`:@@route.delegate-ci.title:CI mappings`,
    loadComponent: () => import('./delegate-ci').then((m) => m.DelegateCi),
  },
  {
    path: 'test',
    title: $localize`:@@route.delegate-ci.test.title:Claim tester`,
    data: { delegate: true },
    loadComponent: () => import('./claim-tester').then((m) => m.ClaimTester),
  },
  {
    path: 'mappings/new',
    title: $localize`:@@route.delegate-ci.mapping.new.title:New mapping`,
    data: { delegate: true },
    canDeactivate: [unsavedChangesGuard],
    loadComponent: () => import('./mapping-editor').then((m) => m.MappingEditor),
  },
  {
    path: 'mappings/:mapping',
    title: $localize`:@@route.delegate-ci.mapping.title:Mapping`,
    data: { delegate: true },
    canDeactivate: [unsavedChangesGuard],
    loadComponent: () => import('./mapping-editor').then((m) => m.MappingEditor),
  },
];

/**
 * The same screens under a project (Q-CI-26), mounted at `/projects/:project/ci` (Q-UI-129): the project's overview, its
 * mapping editor (the issuer travels in the query: `?issuer=`) and the dry run over the project's tier.
 */
export const PROJECT_CI_ROUTES: Routes = [
  {
    path: '',
    title: $localize`:@@route.project-ci.title:CI identity`,
    loadComponent: () => import('./project-ci').then((m) => m.ProjectCi),
  },
  {
    path: 'test',
    title: $localize`:@@route.project-ci.test.title:Claim tester`,
    loadComponent: () => import('./claim-tester').then((m) => m.ClaimTester),
  },
  {
    path: 'mappings/new',
    title: $localize`:@@route.project-ci.mapping.new.title:New mapping`,
    canDeactivate: [unsavedChangesGuard],
    loadComponent: () => import('./mapping-editor').then((m) => m.MappingEditor),
  },
  {
    path: 'mappings/:mapping',
    title: $localize`:@@route.project-ci.mapping.title:Mapping`,
    canDeactivate: [unsavedChangesGuard],
    loadComponent: () => import('./mapping-editor').then((m) => m.MappingEditor),
  },
];
