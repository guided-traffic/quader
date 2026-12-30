import { Component, ElementRef, afterNextRender, computed, effect, inject, signal, untracked, viewChild, Injector } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AgentStatus } from '../../core/agent-status';
import { SessionStore } from '../../core/session-store';
import { durationText } from '../../shared/duration-text';
import { ErrorNotice } from '../../shared/error-notice';
import { Busy } from '../../shared/ui/busy';
import { GrowArea } from '../../shared/ui/grow-area';
import { Loading } from '../../shared/ui/loading';
import { AgentChat, AgentEntry } from './agent-chat';
import { AgentText } from './agent-markdown';

/**
 * The assistant's panel (R-AGENT-013): beside the view from 80 rem, over the view's end below, the whole width on a phone; the view
 * stays usable beside it. A field, the conversation and **New conversation**, no settings (R-UI-067). The answer streams in as it comes;
 * every wait shows the spinner with what it waits for (R-UI-217). The conversation is the panel's one scroll (R-UI-215: a side column
 * beside the page, as the navigation's).
 */
@Component({
  selector: 'quader-agent-panel',
  imports: [AgentText, Busy, ErrorNotice, GrowArea, Loading, RouterLink],
  host: {
    id: 'agent-panel',
    role: 'complementary',
    'aria-labelledby': 'agent-title',
    '(keydown.escape)': 'close()',
  },
  template: `
    <header class="agent-head">
      <h2 id="agent-title" class="agent-title">
        <span class="material-icons" aria-hidden="true">auto_awesome</span>
        <span i18n="@@agent.title">Assistant</span>
      </h2>
      @if (chat.history().length > 0) {
        <button type="button" class="btn btn-tertiary btn-sm" data-testid="agent-new" (click)="newConversation()" i18n="@@agent.new"
          >New conversation</button
        >
      }
      <button
        type="button"
        class="btn btn-icon"
        data-testid="agent-close"
        i18n-aria-label="@@agent.close"
        aria-label="Close the assistant"
        i18n-title="@@agent.close"
        title="Close the assistant"
        (click)="close()"
      >
        <span class="material-icons" aria-hidden="true">close</span>
      </button>
    </header>

    <div #log class="agent-log" data-testid="agent-log">
      @if (chat.entries().length === 0 && !chat.busy()) {
        <div class="agent-intro" data-testid="agent-intro">
          @if (status.visitor()) {
            <p i18n="@@agent.intro.visitor">
              Ask about Quader: its public repositories, or how to set up a client for them. The assistant reads what is public and
              answers in the context of the page you are on.
            </p>
            <p data-testid="agent-visitor" i18n="@@agent.intro.visitor.sign-in">
              You are not signed in: the assistant prepares nothing that needs a sign-in, such as a new repository. The conversation stays
              on this page only, until you reload or close it.
            </p>
          } @else {
            <p i18n="@@agent.intro">
              Ask about Quader: your projects and repositories, or how to set up a client. The assistant reads what you may read, knows
              the page you are on, and can open views and fill in forms for you. It never saves: you check a form and save it yourself.
            </p>
          }
        </div>
      }
      @for (e of chat.entries(); track $index) {
        @if ($index === chat.readFrom()) {
          <p class="agent-left-out" data-testid="agent-left-out" i18n="@@agent.left-out">
            The assistant no longer reads the questions above this line: the conversation is longer than it can take.
          </p>
        }
        @switch (e.kind) {
          @case ('user') {
            <p class="agent-question" data-testid="agent-question">{{ e.text }}</p>
          }
          @case ('assistant') {
            <quader-agent-text class="agent-answer" data-testid="agent-answer" [markdown]="e.text" />
          }
          @case ('action') {
            <p class="agent-action" [class.failed]="!e.done" data-testid="agent-action">
              <span class="material-icons" aria-hidden="true">{{ actionIcon(e) }}</span>
              <span>{{ actionText(e) }}</span>
            </p>
          }
        }
      }
      @if (chat.streaming(); as text) {
        <quader-agent-text class="agent-answer streaming" data-testid="agent-streaming" [markdown]="text" />
      }
      @switch (chat.wait()) {
        @case ('answer') {
          <quader-loading data-testid="agent-wait" i18n="@@agent.wait.answer">Waiting for the answer.</quader-loading>
        }
        @case ('reading') {
          <quader-loading data-testid="agent-wait" i18n="@@agent.wait.reading">Looking it up in Quader.</quader-loading>
        }
        @case ('acting') {
          <quader-loading data-testid="agent-wait" i18n="@@agent.wait.acting">Opening the view and filling in the form.</quader-loading>
        }
      }
      @if (!status.available()) {
        <div class="agent-notice" role="status" data-testid="agent-off">
          <p i18n="@@agent.off">The assistant is off: no language model service is set up.</p>
          @if (session.has('settings:write')) {
            <p>
              <a routerLink="/admin/settings/assistant" i18n="@@agent.off.settings">Set it up in the admin area</a>
            </p>
          }
        </div>
      } @else if (!status.usable()) {
        <p class="agent-notice" role="status" data-testid="agent-not-allowed" i18n="@@agent.not-allowed">
          The assistant is not available to you: its setting does not let you in.
        </p>
      } @else if (refusal(); as text) {
        <p class="agent-notice" role="status" data-testid="agent-refusal">{{ text }}</p>
      } @else if (chat.failure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </div>

    <form data-agent-form="none" class="agent-ask" (submit)="send($event)" novalidate>
      <label class="visually-hidden" for="agent-field" i18n="@@agent.field">Your question</label>
      <textarea
        #field
        id="agent-field"
        class="area-input"
        quaderGrow
        rows="2"
        maxlength="16000"
        aria-describedby="agent-field-hint"
        [value]="draft()"
        [disabled]="!status.usable()"
        (input)="draft.set($any($event.target).value)"
        (keydown.enter)="enter($event)"
      ></textarea>
      <div class="agent-ask-actions">
        <p id="agent-field-hint" class="hint" i18n="@@agent.field.hint">Enter sends, Shift+Enter starts a new line.</p>
        @if (chat.busy()) {
          <button type="button" class="btn btn-default" data-testid="agent-stop" (click)="chat.stop()" i18n="@@agent.stop">Stop</button>
        }
        <button
          type="submit"
          class="btn btn-confirm"
          data-testid="agent-send"
          [disabled]="chat.busy() || !status.usable()"
          [quaderBusy]="chat.busy()"
          i18n="@@agent.send"
        >
          Send
        </button>
      </div>
    </form>
  `,
  styleUrl: './agent-panel.scss',
})
export class AgentPanel {
  protected readonly chat = inject(AgentChat);
  protected readonly status = inject(AgentStatus);
  protected readonly session = inject(SessionStore);
  private readonly injector = inject(Injector);
  private readonly log = viewChild.required<ElementRef<HTMLElement>>('log');
  private readonly field = viewChild.required<ElementRef<HTMLTextAreaElement>>('field');

  /** The question being typed. */
  protected readonly draft = signal('');

  /** The sentence of a refusal the panel says in its own words (R-AGENT-009); null for another failure. */
  protected readonly refusal = computed<string | null>(() => {
    if (this.chat.bounded()) return boundedText();
    const f = this.chat.failure();
    switch (f?.code) {
      case 'agent_limit_reached': {
        const wait = f.retryAfterSeconds;
        return wait === null
          ? $localize`:@@agent.limit:You have used the assistant's budget for today. It returns at midnight UTC.`
          : $localize`:@@agent.limit.in:You have used the assistant's budget for today. It returns at midnight UTC, in ${durationText(wait)}:wait:.`;
      }
      case 'agent_turn_running':
        return $localize`:@@agent.running:Your previous question is still being answered, in this tab or another one. Ask again once it has finished.`;
      case 'agent_turn_bounded':
        return boundedText();
      case 'payload_too_large':
        return tooLargeText();
      default:
        // The question's own messages, which are never left out, are more than a turn takes (R-AGENT-008).
        if (f?.problem?.errors?.some((e) => e.pointer === '/messages')) return tooLargeText();
        return f && f.status === 0 && f.problem === null
          ? $localize`:@@agent.cut:The answer broke off. Ask again.`
          : null;
    }
  });

  constructor() {
    afterNextRender(() => this.field().nativeElement.focus());
    // The conversation follows what comes in, while the reader stands at its end.
    effect(() => {
      this.chat.entries();
      this.chat.streaming();
      this.chat.wait();
      const el = untracked(() => this.log().nativeElement);
      const atEnd = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
      if (atEnd) afterNextRender(() => (el.scrollTop = el.scrollHeight), { injector: this.injector });
    });
  }

  protected async send(event: Event): Promise<void> {
    event.preventDefault();
    const question = this.draft();
    if (question.trim() === '' || this.chat.busy()) return;
    this.draft.set('');
    await this.chat.ask(question);
  }

  /** Enter sends; Shift+Enter, and Enter while an input method composes, start a new line. */
  protected enter(event: Event): void {
    const e = event as KeyboardEvent;
    if (e.shiftKey || e.isComposing) return;
    void this.send(event);
  }

  protected newConversation(): void {
    this.chat.newConversation();
    this.field().nativeElement.focus();
  }

  /** Closes the panel; the focus goes back to the top bar's button. */
  protected close(): void {
    this.status.close();
    document.querySelector<HTMLElement>('.assistant-toggle')?.focus();
  }

  protected actionIcon(e: AgentEntry): string {
    if (e.kind !== 'action') return '';
    if (!e.done) return 'block';
    return e.tool === 'ui_navigate' ? 'open_in_browser' : 'edit_note';
  }

  protected actionText(e: AgentEntry): string {
    if (e.kind !== 'action') return '';
    if (e.tool === 'ui_navigate') {
      return e.done
        ? $localize`:@@agent.action.opened:Opened ${e.detail}:path:.`
        : $localize`:@@agent.action.not-opened:Could not open ${e.detail}:path:.`;
    }
    return e.done
      ? $localize`:@@agent.action.filled:Filled in the form. Check the fields with the mark and save it yourself.`
      : $localize`:@@agent.action.not-filled:Could not fill in the form.`;
  }
}

function tooLargeText(): string {
  return $localize`:@@agent.too-large:This question has gathered more than the assistant can take. Start a new conversation and ask more narrowly.`;
}

function boundedText(): string {
  return $localize`:@@agent.bounded:The assistant took too many steps for this question. Ask again, more narrowly.`;
}
