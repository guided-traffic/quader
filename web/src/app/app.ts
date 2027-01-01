import {
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  PendingTasks,
  Type,
  afterNextRender,
  computed,
  effect,
  inject,
  linkedSignal,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NgComponentOutlet } from '@angular/common';
import { CdkTrapFocus } from '@angular/cdk/a11y';
import { OpenSubmenuOnClick } from './shared/ui/open-submenu-on-click';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ConnectedPosition } from '@angular/cdk/overlay';
import {
  ActivatedRouteSnapshot,
  NavigationEnd,
  NavigationError,
  Router,
  RouterLink,
  RouterOutlet,
} from '@angular/router';
import { filter, map } from 'rxjs';
import { ApiError } from './api/problem';
import { LoginApi } from './api/login-api';
import { Breadcrumbs } from './core/breadcrumbs';
import { FocusOnNavigation } from './core/focus-on-navigation';
import { helpFor } from './core/help-topics';
import { Layout } from './core/layout';
import { NavGroup, NavSection, Navigation, USER_SETTINGS_HOME, YOUR_WORK_SECTION } from './core/navigation';
import { NavState } from './core/nav-state';
import { ProjectContext } from './core/project-context';
import { RecentRepositories } from './core/recent-repositories';
import { ProjectMark } from './shared/ui/project-mark';
import { PreferencesStore } from './core/preferences-store';
import { ThemeStore } from './core/theme-store';
import { TimeFormatStore } from './core/time-format-store';
import { SessionStore } from './core/session-store';
import { SessionExpiry } from './core/session-expiry';
import { Banner } from './shared/banner';
import { CapacityNotice } from './shared/capacity-notice';
import { ErrorNotice } from './shared/error-notice';
import { Notices } from './shared/notices';
import { QuaderMark } from './shared/brand/quader-mark';
import { QuaderAvatar } from './shared/ui/avatar';
import { AvatarStore } from './core/avatar-store';
import { ProjectSwitcher } from './features/projects/project-switcher';
import type { SearchField } from './features/search/search-field';
import { UpstreamDownloadsButton } from './shared/upstream-downloads/upstream-downloads-button';
import { BreadcrumbStep } from './shared/ui/breadcrumb-step';
import { Loading } from './shared/ui/loading';
import { LegalFooter } from './shared/legal-footer';
import { SignedOut } from './shared/signed-out';
import { SessionExpiryDialog } from './shared/session-expiry-dialog';
import { AgentStatus } from './core/agent-status';
import { AgentPanel } from './features/agent/agent-panel';

/** Whether a key typed at `target` is text: a text field, a text area, a select or an editable element. */
function isTextTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  if (target.isContentEditable || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement) return true;
  if (!(target instanceof HTMLInputElement)) return false;
  return !['checkbox', 'radio', 'button', 'submit', 'reset', 'range', 'color', 'file', 'image'].includes(target.type);
}

/** Whether a route on the path to the active screen carries `data: { bare: true }`. */
function isBare(route: ActivatedRouteSnapshot | null): boolean {
  for (let r = route; r; r = r.firstChild) {
    if (r.data['bare'] === true) return true;
  }
  return false;
}

/**
 * Root component (R-UI-002, Q-UI-68, Q-UI-127, Q-UI-129): skip link, the top bar (mark, the search of R-UI-095,
 * Admin button, help, the downloads of R-UI-210, the light and dark toggle, user menu), the sidebar of the current area (the start, a project with its
 * switcher, the user settings behind the user menu's Settings, or the admin area behind the Admin button) with folding groups, collapsible where it is pinned and a drawer
 * below, and the content panel with the breadcrumb trail, banner area and router outlet. A screen whose route carries `data: { bare: true }`
 * (sign-in and signed out, Q-UI-125) stands alone: none of the shell renders around it.
 */
@Component({
  selector: 'quader-root',
  imports: [Loading, CapacityNotice, 
    RouterOutlet,
    RouterLink,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    OpenSubmenuOnClick,
    CdkTrapFocus,
    QuaderMark,
    ProjectMark,
    QuaderAvatar,
    ProjectSwitcher,
    NgComponentOutlet,
    BreadcrumbStep,
    UpstreamDownloadsButton,
    Banner,
    ErrorNotice,
    Notices,
    LegalFooter,
    SignedOut,
    SessionExpiryDialog,
    AgentPanel,
  ],
  // Escape closes the drawer (the key bubbles up from the focus trapped in it); the pinned sidebar stays. `/`, Ctrl+K and ⌘K
  // focus the search (R-UI-095).
  host: { '(keydown.escape)': 'closeDrawer()', '(document:keydown)': 'shortcut($event)' },
  templateUrl: './app.html',
  styleUrl: './app.scss',
})
export class App {
  protected readonly layout = inject(Layout);
  protected readonly session = inject(SessionStore);
  /** The warning before the session ends (R-UI-002): a non-modal dialog, its code loaded when it is first due (`@defer`). */
  protected readonly expiry = inject(SessionExpiry);
  protected readonly avatars = inject(AvatarStore);
  /** Whether the assistant is on for the signed-in user, and whether its panel is open (R-AGENT-013). */
  protected readonly agent = inject(AgentStatus);
  protected readonly navigation = inject(Navigation);
  protected readonly preferences = inject(PreferencesStore);
  private readonly times = inject(TimeFormatStore);
  private readonly themes = inject(ThemeStore);
  protected readonly navState = inject(NavState);
  protected readonly breadcrumbs = inject(Breadcrumbs);
  protected readonly recent = inject(RecentRepositories);
  /** The projects' own icons, for their marks (R-UI-051). */
  protected readonly context = inject(ProjectContext);
  /** The block of the home side bar that ends with **Recently opened**, and the group's id in the stored layout (R-UI-167). */
  protected readonly yourWork = YOUR_WORK_SECTION;
  protected readonly recentGroup = 'recent';
  private readonly router = inject(Router);
  private readonly login = inject(LoginApi);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private readonly main = viewChild.required<ElementRef<HTMLElement>>('main');
  private readonly searchOutlet = viewChild<NgComponentOutlet<SearchField>>(NgComponentOutlet);
  /**
   * The search field's component (R-UI-095), loaded in a chunk of its own so that its code is not part of the first page's: the
   * load starts with the application, beside the session's read and the first screen's code, and the top bar renders only once
   * the first navigation ended, so the field stands in the first top bar as before. Null until it loaded, and where its code could
   * not be loaded; the slot stays empty then, as it does while the side bar is not shown.
   */
  protected readonly searchField = signal<Type<SearchField> | null>(null);
  private readonly signedOutLine = viewChild(SignedOut);

  /**
   * Whether the active screen stands alone (route data `bare`), read when a navigation ends or fails;
   * null until the first one has. A cancelled navigation is left out: a guard's redirect cancels one
   * and starts the next, and the screen is only known when that one ends.
   */
  private readonly bare = toSignal(
    this.router.events.pipe(
      filter((e) => e instanceof NavigationEnd || e instanceof NavigationError),
      map(() => isBare(this.router.routerState.snapshot.root)),
    ),
    { initialValue: null },
  );
  /**
   * The shell renders only around a screen that is not bare, and only after the first navigation ended:
   * opening `/login` directly and arriving there from a guarded route look the same, and the top bar
   * never flashes before the sign-in screen. The router outlet itself never moves, so a screen is
   * created once.
   */
  protected readonly shell = computed(() => this.bare() === false);
  /** No navigation has ended yet: the first screen loads (R-UI-217). */
  protected readonly firstLoad = computed(() => this.bare() === null);
  /**
   * The rest of the delay of every load (Q-UI-1230), counted from the page's start: the spinner of `index.html` that the app replaced
   * may already stand, and the one of the app then shows at once instead of blinking for another 300 ms.
   */
  protected readonly bootDelay = Math.max(0, 300 - Math.round(typeof performance === 'undefined' ? 0 : performance.now()));
  /** The side bar shows once the application knows whether the caller is signed in or anonymous. */
  protected readonly showNav = computed(
    () => this.session.state() === 'authenticated' || this.session.state() === 'anonymous',
  );
  /** The drawer below the pinned width is open. */
  private readonly drawerOpen = signal(false);
  /** The sidebar shows: pinned unless the viewer collapsed it, as a drawer while it is open. */
  protected readonly sidebarOpen = computed(() =>
    this.layout.pinned() ? !this.navState.collapsed() : this.drawerOpen(),
  );
  /**
   * The viewer opened or closed the side bar, so it slides (Q-UI-8320). Read when it enters or leaves the page; false again once the
   * shell, the session or the pinned width changes, since what comes or goes with those stands or is gone at once.
   */
  protected readonly sidebarSlides = linkedSignal({
    source: () => [this.shell(), this.showNav(), this.layout.pinned()],
    computation: () => false,
  });
  private readonly url = toSignal(
    this.router.events.pipe(
      filter((e): e is NavigationEnd => e instanceof NavigationEnd),
      map(() => this.router.url),
    ),
    { initialValue: this.router.url },
  );
  /** The documentation page of the current screen, or the documentation's start (R-UI-050, Q-UI-90). */
  protected readonly help = computed(() => helpFor(this.url()));
  /** The area of the current route: its sidebar shows, and the Admin button is pressed in the admin area. */
  protected readonly area = computed(() => Navigation.areaOf(this.url()));
  protected readonly sidebarArea = computed(() => this.navigation.area(this.area()));
  /**
   * The entry of the side bar that is current: the one whose route is the longest that the page's path starts with (Q-UI-1005). So
   * **Security dashboard** (`/security`) is not current beside **Malware** (`/security/malware`), and a finding of the dashboard
   * (`/security/findings/…`) keeps it current.
   */
  protected readonly currentRoute = computed(() => currentRouteOf(this.url(), this.sidebarArea()?.sections ?? []));
  /**
   * The places of a submenu, the first that fits: beside its entry, on the entry's other side, else below the entry, where a phone has
   * the room. Without the last the submenu opened over the start of its entry at 390 px ("anguage").
   */
  protected readonly submenuPositions: ConnectedPosition[] = [
    { originX: 'end', originY: 'top', overlayX: 'start', overlayY: 'top' },
    { originX: 'start', originY: 'top', overlayX: 'end', overlayY: 'top' },
    { originX: 'start', originY: 'bottom', overlayX: 'start', overlayY: 'top' },
  ];
  /** The user menu's **Settings** opens the user settings area at its first page (the owner, 2026-12-03). */
  protected readonly userSettings = USER_SETTINGS_HOME;
  /** The top bar's toggle: the scheme it switches the view to, for now and unsaved (the owner, 2026-12-03). */
  protected readonly schemeToggle = computed(() =>
    this.preferences.shownScheme() === 'dark'
      ? { icon: 'light_mode', label: $localize`:@@shell.scheme.to-light:Switch to light mode temporarily (not saved)` }
      : { icon: 'dark_mode', label: $localize`:@@shell.scheme.to-dark:Switch to dark mode temporarily (not saved)` },
  );
  /**
   * The session ended during use (R-UI-004): the screen and its data are gone, so a screen left alone no longer shows what the session
   * could read. Set once the dialog is open, which has taken the drafts of the open editors for "Copy draft as JSON"; cleared when the
   * session is loaded again.
   */
  protected readonly signedOut = signal(false);
  /**
   * The dialog "Your session has ended" is open: behind it the page stays empty, since the calm line would say what the dialog says
   * (the owner, 2026-12-02: "Zweimal der Erneut anmelden Button?"). The line comes after "Not now", or at once when the dialog's code
   * could not be loaded.
   */
  protected readonly endedDialogOpen = signal(false);
  /** "Continue without signing in" of the dialog: the visitor's session loads, with the spinner in the empty page (R-UI-217). */
  protected readonly becomingVisitor = signal(false);
  /** The session's failed read, kept while it is read again, so its notice stays in place and counts (R-UI-216). */
  protected readonly loadFailure = computed(() => {
    const state = this.session.state();
    if (state === 'failed') return this.session.loadError() ?? new ApiError(0, null, null);
    return state === 'loading' ? this.session.loadError() : null;
  });

  constructor() {
    inject(FocusOnNavigation).start();
    inject(PendingTasks).run(async () => {
      try {
        const { SearchField } = await import('./features/search/search-field');
        this.searchField.set(SearchField);
      } catch {
        // Without its code the top bar shows no search; every other part of the shell stands.
      }
    });
    // Leaving the drawer's width closes it, so it does not reappear open when the window narrows again.
    effect(() => {
      if (this.layout.pinned()) untracked(() => this.drawerOpen.set(false));
    });
    // Load the preferences (mode, theme, the form of a time) once a session exists; without one the installation's form of a time
    // holds (R-UI-251), so a sign-out leaves no reader's choice behind.
    effect(() => {
      if (this.session.authenticated()) untracked(() => void this.preferences.load());
      else untracked(() => this.times.adoptOwn(null));
    });
    // The theme follows the installation's once it is known that nobody is signed in (R-UI-294); while the session loads, the theme
    // the server painted first stands, which is the reader's own.
    effect(() => {
      const state = this.session.state();
      if (state === 'anonymous' || state === 'ended') untracked(() => this.themes.adoptOwn(null));
    });
    // The uploaded avatar is not part of `whoami` (R-UI-051): read the user record once per signed-in principal.
    effect(() => {
      const principal = this.session.authenticated() ? this.session.whoami()?.principal.id : undefined;
      if (principal) {
        untracked(() => void this.avatars.refresh());
      } else {
        untracked(() => this.avatars.clear());
      }
    });
    // Recently opened shows only what the server confirmed (R-UI-167, Q-UI-662): asked while the home side bar is shown, for the
    // newest stored repositories the session has not asked yet; navigating asks nothing.
    effect(() => {
      const names = this.recent.unconfirmed();
      if (names.length === 0 || !this.shell() || !this.sidebarOpen() || this.area() !== 'home') return;
      untracked(() => void this.recent.confirm(names));
    });
    effect(() => {
      if (this.session.ended()) untracked(() => void this.openSessionDialog('ended'));
      else
        untracked(() => {
          this.signedOut.set(false);
          this.endedDialogOpen.set(false);
          this.becomingVisitor.set(false);
        });
    });
    effect(() => {
      if (this.session.reauthRequired()) untracked(() => void this.openSessionDialog('reauth'));
    });
  }

  /**
   * The dialog of an ended session or of a sign-in again (R-UI-004, R-UI-042). It and the dialog service are loaded when a session first needs
   * them, not with the first page: most visits never show it.
   */
  private async openSessionDialog(kind: 'ended' | 'reauth'): Promise<void> {
    try {
      const [{ QuaderDialog }, { SessionDialog, SIGN_IN }, publicContent] = await Promise.all([
        import('./shared/ui/dialog'),
        import('./shared/session-dialog'),
        kind === 'ended' ? this.publicContent() : Promise.resolve(false),
      ]);
      if (this.destroyRef.destroyed) return;
      const dialog = this.injector.get(QuaderDialog);
      if (kind === 'ended') {
        const ended = dialog.open(SessionDialog, { data: { kind, publicContent }, disableClose: true });
        this.endedDialogOpen.set(true);
        // Opened first, so that it took the drafts of an editor in another dialog; what the others show belongs to the ended session.
        dialog.closeOthers(ended);
        // With public content the other way leads into the public part as a visitor (the owner, 2026-12-02); without it "Not now"
        // puts the calm line in the empty page, and the focus, which went with the screen, on its Sign in again. The dialog's own
        // Sign in again navigates away, so the line does not appear for the moment before the sign-in screen.
        void ended.closed.forEach((result) => {
          if (result === SIGN_IN || this.destroyRef.destroyed) return;
          if (publicContent) {
            void this.continueAsVisitor();
            return;
          }
          this.endedDialogOpen.set(false);
          afterNextRender(() => this.signedOutLine()?.focus(), { injector: this.injector });
        });
        return;
      }
      const ref = dialog.open(SessionDialog, { data: { kind } });
      // `afterClosed` is an observable; the flag only has to be cleared, so use the promise form.
      void ref.closed.forEach(() => this.session.clearReauthRequired());
    } finally {
      // After the dialog took the drafts, and also when its code could not be loaded: the screen's data does not stay.
      if (kind === 'ended' && !this.destroyRef.destroyed && this.session.ended()) this.signedOut.set(true);
    }
  }

  /** Whether the installation shows public content to visitors (R-UI-057); a failed read counts as none, the calm line then stands. */
  private async publicContent(): Promise<boolean> {
    try {
      return (await this.login.options()).publicContent;
    } catch {
      return false;
    }
  }

  /**
   * "Continue without signing in" after the session ended during use (the owner, 2026-12-02: "Wenn man die Sitzung nicht verlängert
   * und es einen public Teil gibt, finde ich, sollte es dahin weiter gehen."). The tab loads the visitor's session (Q-UI-713: the
   * dialog has told the caller, so the ended session's cookie makes a visitor) and the screen comes back as a visitor sees it; a
   * screen only a signed-in caller has (route data `sessionOnly`: the admin area, the user settings, the security dashboard) gives way to
   * the start page. The focus goes to the main region, since what had it went with the screen.
   */
  private async continueAsVisitor(): Promise<void> {
    this.becomingVisitor.set(true);
    if (this.screenNeedsSession()) {
      // The guard of the start page loads the visitor's session.
      await this.router.navigateByUrl('/');
    } else {
      await this.session.load();
    }
    if (this.destroyRef.destroyed) return;
    afterNextRender(() => this.main().nativeElement.focus(), { injector: this.injector });
  }

  /** Whether a route of the active screen is one only a signed-in caller has (route data `sessionOnly`). */
  private screenNeedsSession(): boolean {
    for (let r: ActivatedRouteSnapshot | null = this.router.routerState.snapshot.root; r; r = r.firstChild) {
      if (r.data['sessionOnly']) return true;
    }
    return false;
  }

  /** Skip link target: moves focus to the main heading, or to the main region without one. */
  protected skipToMain(event: Event): void {
    event.preventDefault();
    const region = this.main().nativeElement;
    const heading = region.querySelector<HTMLElement>('h1');
    (heading ?? region).focus();
  }

  protected openSidebar(): void {
    this.sidebarSlides.set(true);
    if (this.layout.pinned()) this.navState.setCollapsed(false);
    else this.drawerOpen.set(true);
  }

  /** "Collapse sidebar": collapses the pinned sidebar (stored), closes the drawer. */
  protected closeSidebar(): void {
    this.sidebarSlides.set(true);
    if (this.layout.pinned()) this.navState.setCollapsed(true);
    else this.drawerOpen.set(false);
  }

  /** A link in the drawer, or Escape in it, closes it; the pinned sidebar stays. */
  protected closeDrawer(): void {
    if (this.layout.pinned() || !this.drawerOpen()) return;
    this.sidebarSlides.set(true);
    this.drawerOpen.set(false);
  }

  protected go(url: string): void {
    void this.router.navigateByUrl(url);
  }

  /** A folded group that holds the current page still shows it, by a mark on the group. */
  protected groupActive(group: NavGroup): boolean {
    const url = this.url();
    return group.items.some((i) => url === i.route || url.startsWith(i.route + '/') || url.startsWith(i.route + '?'));
  }

  /**
   * The search's keys (R-UI-095, Q-UI-401): Ctrl+K and ⌘K always; `/` while the field's preference allows it and the focus is not
   * where the key is text (a text field, a text area, a select or an editable element). The key is not typed into the field.
   */
  protected shortcut(event: KeyboardEvent): void {
    const search = this.searchOutlet()?.componentInstance;
    if (!search || event.defaultPrevented || event.altKey) return;
    const chord = (event.ctrlKey || event.metaKey) && !event.shiftKey && event.key.toLowerCase() === 'k';
    const slash = event.key === '/' && !event.ctrlKey && !event.metaKey && search.slashOn() && !isTextTarget(event.target);
    if (!chord && !slash) return;
    event.preventDefault();
    search.focus();
  }

  protected setLocale(locale: 'en' | 'de'): void {
    void this.preferences.setLocale(locale);
  }

  protected signOut(): void {
    void this.session.signOut();
  }

  protected retrySession(): void {
    void this.session.reload();
  }
}

/** The route of the side bar's entry that is current for a URL: the longest route the URL's path is or lies below; null for none. */
export function currentRouteOf(url: string, sections: readonly NavSection[]): string | null {
  const path = url.split(/[?#]/)[0] ?? '';
  let best: string | null = null;
  for (const s of sections) {
    for (const e of s.entries) {
      for (const route of e.kind === 'item' ? [e.route] : e.items.map((i) => i.route)) {
        if ((path === route || path.startsWith(route + '/')) && route.length > (best?.length ?? -1)) best = route;
      }
    }
  }
  return best;
}
