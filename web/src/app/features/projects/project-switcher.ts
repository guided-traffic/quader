import { Component, ElementRef, Injector, afterNextRender, computed, inject, input, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Project } from '../../api/projects-api';
import { ProjectContext } from '../../core/project-context';
import { isUpstreamProject } from '../../core/upstream-project';
import { ProjectMark } from '../../shared/ui/project-mark';

/** How many matches the switcher lists at once; a longer list is narrowed by typing. */
const SHOWN = 20;

/**
 * The project switcher on top of a project's sidebar (Q-UI-129): the project the screens are in, and a panel with a search
 * field, the recently visited projects and the matches. It is a disclosure, not a menu: the panel holds a text field, so
 * the button announces `aria-expanded`, Escape closes the panel and returns the focus to the button, and a choice is a
 * link to the project (its repositories). `label` names the project in the button.
 */
@Component({
  selector: 'quader-project-switcher',
  imports: [ProjectMark, RouterLink],
  host: {
    '(document:click)': 'outside($event)',
    '(keydown.escape)': 'escape($event)',
  },
  template: `
    <button
      #trigger
      type="button"
      class="switcher-button"
      [attr.aria-expanded]="open()"
      aria-controls="project-switcher-panel"
      (click)="toggle()"
    >
      <quader-project-mark [key]="current() ?? ''" [name]="label()" [imageUrl]="context.pictureOf(current() ?? '')" size="medium" />
      <span class="switcher-text">
        <!-- A name longer than the side bar is cut with an ellipsis; the title offers it whole (R-UI-171). On the name, not the button:
             the button's title would be its accessible description and repeat the name its content gives. -->
        <!-- No visibility icon before the name, for any project: the name stands whole in the side bar's room, and the level is shown
             where a project is chosen or managed (Q-UI-2495). -->
        <span class="switcher-name" translate="no" [attr.title]="label()">{{ label() }}</span>
        <span class="visually-hidden">&ngsp;<ng-container i18n="@@switcher.button">Switch project</ng-container></span>
      </span>
      <span class="material-icons switcher-chevron" aria-hidden="true">unfold_more</span>
    </button>
    @if (open()) {
      <div id="project-switcher-panel" animate.enter="dropdown-in" animate.leave="dropdown-out" class="switcher-panel" role="group" aria-labelledby="project-switcher-title">
        <p id="project-switcher-title" class="visually-hidden" i18n="@@switcher.title">Projects</p>
        <input
          #search
          type="search"
          class="switcher-search"
          autocomplete="off"
          spellcheck="false"
          i18n-aria-label="@@switcher.search"
          aria-label="Find a project"
          i18n-placeholder="@@switcher.search"
          placeholder="Find a project"
          [value]="query()"
          (input)="query.set($any($event.target).value)"
        />
        @if (recent().length > 0 && query().trim() === '') {
          <p class="switcher-heading" i18n="@@switcher.recent">Recently opened</p>
          <!-- In each list of the panel a name or a key longer than its line is cut with an ellipsis, its title the whole (R-UI-171). -->
          <ul class="switcher-list">
            @for (p of recent(); track p.key) {
              <li>
                <a class="switcher-item" [routerLink]="['/projects', p.key]" (click)="close(false)">
                  <quader-project-mark size="medium" [key]="p.key" [name]="p.displayName" [imageUrl]="context.pictureOf(p.key)" />
                  <span class="switcher-name" translate="no" [attr.title]="p.displayName">{{ p.displayName }}</span>
                  <span class="switcher-key" translate="no" [attr.title]="p.key">{{ p.key }}</span>
                </a>
              </li>
            }
          </ul>
        }
        <!-- The built-in project in a group of its own above the caller's projects (Q-UI-1877): no team owns it, so it is not one of
             "Your projects"; it keeps its place first among the matches (Q-UI-837). -->
        @if (builtInMatch(); as b) {
          <p class="switcher-heading" i18n="@@projects.built-in">Built-in</p>
          <ul class="switcher-list">
            <li>
              <a class="switcher-item" [routerLink]="['/projects', b.key]" [attr.aria-current]="b.key === current() ? 'true' : null" (click)="close(false)">
                <quader-project-mark size="medium" [key]="b.key" [name]="b.displayName" />
                <span class="switcher-name" translate="no" [attr.title]="b.displayName">{{ b.displayName }}</span>
                <span class="switcher-key" translate="no" [attr.title]="b.key">{{ b.key }}</span>
              </a>
            </li>
          </ul>
        }
        @if (matches().length > 0) {
          <p class="switcher-heading" i18n="@@switcher.all">Your projects</p>
          <ul class="switcher-list">
            @for (p of matches(); track p.key) {
              <li>
                <a
                  class="switcher-item"
                  [routerLink]="['/projects', p.key]"
                  [attr.aria-current]="p.key === current() ? 'true' : null"
                  (click)="close(false)"
                >
                  <quader-project-mark size="medium" [key]="p.key" [name]="p.displayName" [imageUrl]="context.pictureOf(p.key)" />
                  <span class="switcher-name" translate="no" [attr.title]="p.displayName">{{ p.displayName }}</span>
                  <span class="switcher-key" translate="no" [attr.title]="p.key">{{ p.key }}</span>
                </a>
              </li>
            }
          </ul>
        } @else if (!builtInMatch()) {
          <p class="switcher-heading" i18n="@@switcher.all">Your projects</p>
          <p class="switcher-empty" role="status" i18n="@@switcher.none">No project matches.</p>
        }
        <a class="switcher-all" routerLink="/projects" (click)="close(false)" i18n="@@switcher.overview">All projects</a>
      </div>
    }
  `,
})
export class ProjectSwitcher {
  /** The name shown in the button: the project's display name, else its key. */
  readonly label = input.required<string>();

  protected readonly context = inject(ProjectContext);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly trigger = viewChild.required<ElementRef<HTMLButtonElement>>('trigger');
  private readonly search = viewChild<ElementRef<HTMLInputElement>>('search');

  protected readonly open = signal(false);
  protected readonly query = signal('');
  protected readonly current = this.context.key;

  /** The recently visited projects that still exist, newest first, without the current one. */
  protected readonly recent = computed<readonly Project[]>(() => {
    const known = new Map(this.context.projects().map((p) => [p.key, p]));
    return this.context
      .recent()
      .filter((k) => k !== this.current())
      .flatMap((k) => {
        const p = known.get(k);
        return p ? [p] : [];
      });
  });
  /** The projects whose key or display name holds the search's text, in the answer's order. */
  private readonly matching = computed<readonly Project[]>(() => {
    const q = this.query().trim().toLowerCase();
    return this.context.projects().filter((p) => !q || p.key.includes(q) || p.displayName.toLowerCase().includes(q));
  });
  /** The built-in project `upstream` while it matches, in its own group above the caller's projects (Q-UI-1877, Q-UI-837). */
  protected readonly builtInMatch = computed<Project | null>(() => this.matching().find((p) => isUpstreamProject(p.key)) ?? null);
  /** The caller's projects that match, without the built-in one; the recent ones keep their own order. */
  protected readonly matches = computed<readonly Project[]>(() =>
    this.matching()
      .filter((p) => !isUpstreamProject(p.key))
      .slice(0, SHOWN),
  );

  protected toggle(): void {
    if (this.open()) this.close(false);
    else {
      this.query.set('');
      this.open.set(true);
      // The field is created by the render that opens the panel; focus it once that render is done. A microtask ran before the
      // render (zoneless change detection), found no field and left the focus on the button, whose project mark then stood in the
      // accent of a focused row in every picture of the open panel (Q-UI-2568).
      afterNextRender(() => this.search()?.nativeElement.focus(), { injector: this.injector });
    }
  }

  protected close(refocus: boolean): void {
    this.open.set(false);
    if (refocus) this.trigger().nativeElement.focus();
  }

  protected escape(event: Event): void {
    if (!this.open()) return;
    event.stopPropagation();
    this.close(true);
  }

  protected outside(event: Event): void {
    if (this.open() && !this.host.nativeElement.contains(event.target as Node)) this.open.set(false);
  }
}
