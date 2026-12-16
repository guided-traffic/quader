import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';
import { AgentAction, AgentMessage, AgentView } from '../../api/agent-api';
import { AGENT_FORMS, formsOn, pathOf, viewOf } from '../../core/agent-registry';
import { AgentTrail } from '../../core/agent-trail';
import { AgentForms, withoutSecrets } from '../../shared/agent-fill';

/** How long a fill waits for a dialog it opened to show its form. */
const DIALOG_WAIT_MS = 2_000;
/** How long a fill waits for a form to read what its fields show (`AgentFillTarget.ready`) before it fills what shows. */
const READY_WAIT_MS = 5_000;

/** What an action did, as the model reads it in the tool message that answers it (R-AGENT-011). */
export interface ActionResult {
  readonly done: boolean;
  readonly [member: string]: unknown;
}

/**
 * The browser's half of the assistant's UI tools (R-AGENT-011): the view a turn carries, and the actions the server sends, carried out
 * through the router and the forms' own models (`AgentForms`). Nothing here submits a form (R-AGENT-004).
 */
@Injectable({ providedIn: 'root' })
export class AgentViewer {
  private readonly router = inject(Router);
  private readonly forms = inject(AgentForms);
  private readonly trail = inject(AgentTrail);

  /**
   * What the user sees now (Q-AGENT-20): the page's title, the registry's route, the query, the open dialog, the forms, the open form's
   * values, and the views opened since the previous turn (R-AGENT-002), which this takes from the trail: each turn sends them once.
   */
  view(): AgentView {
    const url = this.router.url;
    const tree = this.router.parseUrl(url);
    const match = viewOf(url);
    const query: Record<string, string> = {};
    for (const [name, value] of Object.entries(tree.queryParams)) query[name] = Array.isArray(value) ? String(value[0] ?? '') : String(value);
    const dialog = this.openDialog();
    const current = this.forms.current();
    return {
      title: this.trail.title(),
      route: match?.route ?? (url.split(/[?#]/)[0] ?? '/'),
      params: match?.params ?? {},
      query,
      ...(dialog ? { dialog } : {}),
      forms: formsOn(document),
      ...(current
        ? { form: { id: current.form, values: withoutSecrets(current.values(), current.form) as Readonly<Record<string, unknown>> } }
        : {}),
      trail: this.trail.take().map((e) => {
        const m = viewOf(e.path);
        return { title: e.title, route: m?.route ?? e.path, params: m?.params ?? {} };
      }),
    };
  }

  /** Carries out one action and answers it with the tool message the next turn sends. */
  async carryOut(action: AgentAction): Promise<AgentMessage> {
    let result: ActionResult;
    try {
      result =
        action.tool === 'ui_navigate'
          ? await this.navigate(action.arguments)
          : action.tool === 'form_fill'
            ? await this.fill(action.arguments)
            : { done: false, reason: `The browser does not know the action ${action.tool}.` };
    } catch {
      result = { done: false, reason: 'The browser could not carry the action out.' };
    }
    return { role: 'tool', tool_call_id: action.id, content: JSON.stringify(result) };
  }

  /** `ui_navigate`: the route with its parameters and query, then the dialog where the view offers to open it. Nothing is saved. */
  private async navigate(args: Readonly<Record<string, unknown>>): Promise<ActionResult> {
    const route = typeof args['route'] === 'string' ? args['route'] : '';
    const path = pathOf(route, strings(args['params']));
    if (path === null) return { done: false, reason: `The route ${route} with these parameters is no view of the registry.` };
    const query = new URLSearchParams(strings(args['query'])).toString();
    const opened = await this.router.navigateByUrl(this.router.parseUrl(query ? `${path}?${query}` : path));
    if (!opened && viewOf(this.router.url)?.route !== route) {
      return { done: false, reason: 'The view did not open: the user kept the view, for example to keep unsaved changes.' };
    }
    const dialog = typeof args['dialog'] === 'string' ? args['dialog'] : '';
    const shown = dialog ? this.forms.open(dialog) : true;
    if (shown !== true) {
      return {
        done: true,
        path,
        dialog:
          typeof shown === 'string'
            ? `not opened: ${shown}`
            : `not opened: this view does not open the dialog ${dialog} for the assistant; tell the user which button opens it`,
      };
    }
    return { done: true, path, ...(dialog ? { dialog: 'opened' } : {}) };
  }

  /**
   * `form_fill`: the form's own fill, after opening its dialog where the view offers it. A form without a fill of its own, or one that
   * is not on the view, is answered with the reason, so the model can tell the user what to enter or lead there first.
   */
  private async fill(args: Readonly<Record<string, unknown>>): Promise<ActionResult> {
    const form = typeof args['form'] === 'string' ? args['form'] : '';
    const values = args['values'];
    if (typeof values !== 'object' || values === null || Array.isArray(values)) return { done: false, reason: 'The values are no object.' };
    let target = this.forms.target(form);
    if (!target) {
      const opened = this.forms.open(form);
      if (typeof opened === 'string') return { done: false, reason: opened };
      if (opened) target = await this.waitFor(form);
    }
    if (!target) {
      const known = (AGENT_FORMS as readonly string[]).includes(form);
      const onPage = (formsOn(document) as readonly string[]).includes(form);
      return {
        done: false,
        reason: !known
          ? `No form of the registry is named ${form}.`
          : onPage
            ? `The form ${form} on the user's view does not take a fill from the assistant yet: tell the user the values to enter.`
            : `The form ${form} is not on the user's view: open its view first with ui_navigate.`,
      };
    }
    if (target.ready) await Promise.race([target.ready().catch(() => undefined), new Promise((resolve) => setTimeout(resolve, READY_WAIT_MS))]);
    const outcome = target.fill(values as Readonly<Record<string, unknown>>);
    return {
      done: outcome.set.length > 0 || (outcome.note !== undefined && outcome.refused.length === 0),
      form,
      set: outcome.set,
      ...(outcome.refused.length > 0 ? { refused: outcome.refused } : {}),
      ...(outcome.note ? { note: outcome.note } : {}),
    };
  }

  /** The form of a dialog that was just opened, once it shows; null when it does not show in time. */
  private async waitFor(form: string): Promise<ReturnType<AgentForms['target']>> {
    const until = Date.now() + DIALOG_WAIT_MS;
    for (;;) {
      const target = this.forms.target(form);
      if (target || Date.now() > until) return target;
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
  }

  /** The registry's form of the open dialog, by its marker; none while no dialog is open. */
  private openDialog(): string | null {
    const overlay = document.querySelector('.cdk-overlay-container');
    return overlay ? (formsOn(overlay)[0] ?? null) : null;
  }
}

/** An object of strings: the parameters and the query of an action; anything else is left out. */
function strings(value: unknown): Record<string, string> {
  const out: Record<string, string> = {};
  if (typeof value !== 'object' || value === null) return out;
  for (const [name, v] of Object.entries(value)) {
    if (typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean') out[name] = String(v);
  }
  return out;
}
