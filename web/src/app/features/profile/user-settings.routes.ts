import { Routes } from '@angular/router';

/**
 * The user settings area (the owner, 2026-12-03): one page per category of its side bar. R-UI-029: the profile, the personal tokens,
 * the preferences and the sessions; R-UI-185: the caller's own usage; R-UI-284: the Ollama keys. `/user-settings` alone opens the profile.
 */
export const USER_SETTINGS_ROUTES: Routes = [
  { path: '', pathMatch: 'full', redirectTo: 'profile' },
  {
    path: 'profile',
    title: $localize`:@@route.profile.title:Profile`,
    loadComponent: () => import('./profile').then((m) => m.Profile),
  },
  {
    path: 'tokens',
    title: $localize`:@@route.profile.tokens.title:Personal tokens`,
    loadComponent: () => import('./profile-tokens').then((m) => m.ProfileTokens),
  },
  {
    // The public keys of the Ollama servers that sign in as the user (R-UI-284); the side bar offers it where Ollama is used (Q-UI-1981).
    path: 'ollama-keys',
    title: $localize`:@@ollama-key.heading:Ollama keys`,
    loadComponent: () => import('./profile-ollama-keys').then((m) => m.ProfileOllamaKeys),
  },
  {
    path: 'preferences',
    title: $localize`:@@route.profile.preferences.title:Preferences`,
    loadComponent: () => import('./preferences').then((m) => m.Preferences),
  },
  {
    path: 'sessions',
    title: $localize`:@@route.profile.sessions.title:Sessions`,
    loadComponent: () => import('./profile-sessions').then((m) => m.ProfileSessions),
  },
  {
    path: 'connected-accounts',
    title: $localize`:@@route.profile.connected-accounts.title:Connected accounts`,
    loadComponent: () => import('./connected-accounts').then((m) => m.ConnectedAccounts),
  },
  {
    path: 'usage',
    title: $localize`:@@profile.usage.heading:Usage`,
    loadComponent: () => import('../usage/profile-usage').then((m) => m.ProfileUsage),
  },
];
