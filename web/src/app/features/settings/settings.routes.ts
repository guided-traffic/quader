import { Routes } from '@angular/router';
import { capabilityGuard } from '../../core/auth-guard';
import { unsavedChangesGuard } from '../../shared/unsaved-guard';

/**
 * The group Settings of the admin area (Q-UI-326): General (R-UI-033) first, where `/admin/settings` leads, then Authentication
 * (R-UI-031), then Malware scanning (R-MAL-023, Q-UI-870), whose entry the side bar shows while the scanning is on, Vulnerability
 * scanning (R-VULN-053), Signatures
 * (R-SIG-036), Storage (R-UI-262, with its section Download links of R-UI-200), Outbound proxies (Q-UI-2080), Client certificates (Q-UI-2102), Assistant (R-AGENT-001) and Property sets
 * (Q-UI-1842). The other P1 pages join the
 * group when they are built.
 */
export const SETTINGS_ROUTES: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'general' },
  {
    path: 'general',
    title: $localize`:@@route.settings.general.title:General settings`,
    loadComponent: () => import('./general-settings').then((m) => m.GeneralSettings),
  },
  {
    path: 'auth',
    title: $localize`:@@route.settings.auth.title:Authentication settings`,
    loadComponent: () => import('./auth-settings').then((m) => m.AuthSettings),
  },
  {
    path: 'malware',
    title: $localize`:@@route.settings.malware.title:Malware scanning`,
    loadComponent: () => import('./malware-settings').then((m) => m.MalwareSettingsPage),
  },
  {
    // Beside the malware scanning's page, built as it (R-VULN-053, Q-VULN-298): the image scanning's scanners, state and database.
    path: 'vulnerabilities',
    title: $localize`:@@route.settings.vulnerabilities.title:Vulnerability scanning`,
    loadComponent: () => import('./vulnerability-settings').then((m) => m.VulnerabilitySettingsPage),
  },
  {
    // The fourth page of the group (R-SIG-036): the trust anchors, the switch for project Owners, blocks and the public root.
    path: 'signatures',
    title: $localize`:@@route.settings.signatures.title:Signatures`,
    loadComponent: () => import('./signature-settings').then((m) => m.SignatureSettingsPage),
  },
  {
    // The fifth page of the group (R-UI-262, ADR-316): the stored content, and its one setting, Download links (R-UI-200).
    path: 'storage',
    title: $localize`:@@route.settings.storage.title:Storage settings`,
    loadComponent: () => import('./storage/storage-page').then((m) => m.StoragePage),
  },
  {
    // After Storage (repositories-and-proxy.md R-REPO-037, Q-UI-2080): the named outbound proxies, and a proxy's editor (Q-UI-2081).
    // A route without a component of its own, so that the trail of the editor reads Settings / Outbound proxies / <name>.
    path: 'outbound-proxies',
    title: $localize`:@@route.settings.outbound-proxies.title:Outbound proxies`,
    children: [
      {
        path: '',
        pathMatch: 'full',
        loadComponent: () => import('./outbound-proxies-page').then((m) => m.OutboundProxiesPage),
      },
      {
        path: 'new',
        title: $localize`:@@route.settings.outbound-proxies.new.title:New outbound proxy`,
        loadComponent: () => import('./outbound-proxy-editor').then((m) => m.OutboundProxyEditor),
        canDeactivate: [unsavedChangesGuard],
      },
      {
        path: ':name',
        title: (route) => route.paramMap.get('name') ?? '',
        loadComponent: () => import('./outbound-proxy-editor').then((m) => m.OutboundProxyEditor),
        canDeactivate: [unsavedChangesGuard],
      },
    ],
  },
  {
    // Beside Outbound proxies (repositories-and-proxy.md R-REPO-034, Q-UI-2102): the client certificates for upstreams, and a
    // certificate's page (Q-UI-2103). A route without a component of its own, so that the trail reads Settings / Client certificates / <name>.
    path: 'client-certificates',
    title: $localize`:@@route.settings.client-certificates.title:Client certificates`,
    children: [
      {
        path: '',
        pathMatch: 'full',
        loadComponent: () => import('./client-certificates-page').then((m) => m.ClientCertificatesPage),
      },
      {
        path: 'new',
        title: $localize`:@@route.settings.client-certificates.new.title:New client certificate`,
        loadComponent: () => import('./client-certificates-editor').then((m) => m.ClientCertificatesEditor),
        canDeactivate: [unsavedChangesGuard],
      },
      {
        path: ':name',
        title: (route) => route.paramMap.get('name') ?? '',
        loadComponent: () => import('./client-certificates-editor').then((m) => m.ClientCertificatesEditor),
      },
    ],
  },
  {
    // After Client certificates (agent.md R-AGENT-001): the assistant's model endpoint, its key, who may use it, and behind Advanced
    // its limits; under it what each user used (R-AGENT-009, Q-UI-2224), for usage:read. A route without a component of its own, so
    // that the trail of the usage reads Settings / Assistant / Assistant usage.
    path: 'assistant',
    title: $localize`:@@route.settings.assistant.title:Assistant`,
    children: [
      {
        path: '',
        pathMatch: 'full',
        loadComponent: () => import('./agent-settings').then((m) => m.AgentSettingsPage),
        canDeactivate: [unsavedChangesGuard],
      },
      {
        path: 'usage',
        title: $localize`:@@route.settings.assistant.usage.title:Assistant usage`,
        canActivate: [capabilityGuard('usage:read')],
        loadComponent: () => import('./agent-usage-page').then((m) => m.AgentUsagePage),
      },
    ],
  },
  {
    // After Storage (storage.md R-STOR-021, Q-UI-1842): the property sets the editor of a file's properties offers, and a set's editor.
    // A route without a component of its own, so that the trail of the editor reads Settings / Property sets / <name>.
    path: 'property-sets',
    title: $localize`:@@route.settings.property-sets.title:Property sets`,
    children: [
      {
        path: '',
        pathMatch: 'full',
        loadComponent: () => import('../property-sets/property-sets-page').then((m) => m.PropertySetsPage),
      },
      {
        path: 'new',
        title: $localize`:@@route.settings.property-sets.new.title:New property set`,
        loadComponent: () => import('../property-sets/property-set-editor').then((m) => m.PropertySetEditor),
        canDeactivate: [unsavedChangesGuard],
      },
      {
        path: ':name',
        title: (route) => route.paramMap.get('name') ?? '',
        loadComponent: () => import('../property-sets/property-set-editor').then((m) => m.PropertySetEditor),
        canDeactivate: [unsavedChangesGuard],
      },
    ],
  },
];
