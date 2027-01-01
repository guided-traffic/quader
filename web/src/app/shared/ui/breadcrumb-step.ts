import { ChangeDetectionStrategy, Component, Directive, ElementRef, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { cutText } from './cut';
import { Tooltip } from './tooltip';

/** The label of a step on its one line: whether the line cuts it (`cut`). */
@Directive({ selector: '[quaderCutLabel]', exportAs: 'quaderCutLabel', host: { class: 'breadcrumb-label clamped' } })
export class CutLabel {
  readonly quaderCutLabel = input.required<string>();
  private readonly el = inject<ElementRef<HTMLElement>>(ElementRef);
  readonly cut = cutText({ element: () => this.el, text: () => this.quaderCutLabel() });
}

/**
 * One step of the breadcrumb (R-UI-003, Q-UI-142340), a link or, for the page itself and an area without a page, its name. The label
 * stands on one line: at most 32 characters wide, the page's own as wide as the row, and ends in an ellipsis where it is longer
 * (_shell.scss). A step that is cut says its whole label on hover, on focus and, where it is no link, by a tap; one that is not cut has
 * no tooltip and is no tab stop. Assistive technology reads the whole label in both cases.
 */
@Component({
  selector: 'quader-breadcrumb-step',
  imports: [CutLabel, RouterLink, Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (commands(); as to) {
      <a #step="quaderCutLabel" [quaderCutLabel]="label()" [routerLink]="to" [attr.translate]="literal() ? 'no' : null" [quaderTooltip]="step.cut() ? label() : ''">{{
        label()
      }}</a>
    } @else {
      <span
        #step="quaderCutLabel"
        [quaderCutLabel]="label()"
        [attr.aria-current]="current() ? 'page' : null"
        [attr.translate]="literal() ? 'no' : null"
        [attr.tabindex]="step.cut() ? 0 : null"
        [quaderTooltip]="step.cut() ? label() : ''"
        [quaderTooltipPin]="true"
        >{{ label() }}</span
      >
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class BreadcrumbStep {
  readonly label = input.required<string>();
  /** The router's commands of the step's page; null for a step that is only a name. */
  readonly commands = input<readonly string[] | null>(null);
  /** The label is data (a repository key, a package's name): not translated. */
  readonly literal = input(false);
  /** The step is the page itself. */
  readonly current = input(false);
}
