import { Component, computed, input } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { RouterLink } from '@angular/router';

/**
 * The assistant's answer as Markdown without raw HTML and without images (R-AGENT-015, Q-AGENT-21). The text is parsed into blocks and
 * pieces that the template binds as text, never as HTML: a tag the model wrote stays its characters, an image becomes its alternative
 * text, so no answer makes the browser fetch an address. A link within the installation opens in place; a link to another origin shows
 * its whole address and opens a new tab, only on a click; any other address (`javascript:`, `data:`) stays the text it was written as.
 */

/** A piece of a line. */
export type Inline =
  | { readonly kind: 'text' | 'code' | 'strong' | 'em'; readonly text: string }
  /** A path of the UI, opened in place by the router. */
  | { readonly kind: 'route'; readonly text: string; readonly path: string }
  /** An address of another origin: its text is the address. */
  | { readonly kind: 'link'; readonly text: string; readonly href: string };

export type Block =
  | { readonly kind: 'p'; readonly inlines: readonly Inline[] }
  | { readonly kind: 'heading'; readonly inlines: readonly Inline[] }
  | { readonly kind: 'list'; readonly ordered: boolean; readonly items: readonly (readonly Inline[])[] }
  | { readonly kind: 'code'; readonly text: string };

/** The path below the UI's base (`/ui/`) of an address on the page's origin, or null for another origin or no web address. */
export function routeOf(href: string, origin: string): string | null {
  if (href.startsWith('/') && !href.startsWith('//')) return href.replace(/^\/ui(?=\/|$)/, '') || '/';
  try {
    const url = new URL(href);
    if (url.origin !== origin) return null;
    return (url.pathname.replace(/^\/ui(?=\/|$)/, '') || '/') + url.search + url.hash;
  } catch {
    return null;
  }
}

/** An address of another origin the answer may link to: `https` or `http`, without a user name or password; null for any other. */
export function foreignHref(href: string): string | null {
  try {
    const url = new URL(href);
    return (url.protocol === 'https:' || url.protocol === 'http:') && url.username === '' && url.password === '' ? url.href : null;
  } catch {
    return null;
  }
}

const INLINE = /(`+)([^`]+?)\1|!\[([^\]\n]*)\]\(([^)\s]*)\)|\[([^\]\n]+)\]\(([^)\s]+)\)|\*\*([^*\n]+)\*\*|__([^_\n]+)__|\*([^*\n]+)\*|_([^_\n]+)_/g;

/** The pieces of a line of Markdown. */
export function inlines(line: string, origin: string): Inline[] {
  const out: Inline[] = [];
  const text = (s: string): void => {
    if (s === '') return;
    const last = out.at(-1);
    if (last?.kind === 'text') out[out.length - 1] = { kind: 'text', text: last.text + s };
    else out.push({ kind: 'text', text: s });
  };
  let at = 0;
  for (const m of line.matchAll(INLINE)) {
    text(line.slice(at, m.index));
    at = m.index + m[0].length;
    if (m[2] !== undefined) out.push({ kind: 'code', text: m[2] });
    else if (m[4] !== undefined) text(m[3] ?? '');
    else if (m[6] !== undefined) {
      const route = routeOf(m[6], origin);
      const foreign = route === null ? foreignHref(m[6]) : null;
      if (route !== null) out.push({ kind: 'route', text: m[5] ?? '', path: route });
      else if (foreign !== null) out.push({ kind: 'link', text: foreign, href: foreign });
      else text(m[0]);
    } else if (m[7] !== undefined || m[8] !== undefined) out.push({ kind: 'strong', text: m[7] ?? m[8] ?? '' });
    else out.push({ kind: 'em', text: m[9] ?? m[10] ?? '' });
  }
  text(line.slice(at));
  return out;
}

const LIST_ITEM = /^\s{0,3}(?:([-*+])|(\d{1,9})[.)])\s+(.*)$/;

/** The blocks of an answer: paragraphs, headings, lists and fenced code; a blank line ends a block. */
export function blocks(markdown: string, origin: string): Block[] {
  const out: Block[] = [];
  const lines = markdown.replace(/\r\n?/g, '\n').split('\n');
  let para: string[] = [];
  let list: { ordered: boolean; items: string[] } | null = null;
  const flush = (): void => {
    if (para.length > 0) out.push({ kind: 'p', inlines: inlines(para.join(' '), origin) });
    para = [];
    if (list) out.push({ kind: 'list', ordered: list.ordered, items: list.items.map((i) => inlines(i, origin)) });
    list = null;
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? '';
    const fence = /^\s{0,3}(```|~~~)/.exec(line);
    if (fence) {
      flush();
      const code: string[] = [];
      for (i++; i < lines.length && !(lines[i] ?? '').trimStart().startsWith(fence[1] ?? '```'); i++) code.push(lines[i] ?? '');
      out.push({ kind: 'code', text: code.join('\n') });
      continue;
    }
    if (line.trim() === '') {
      flush();
      continue;
    }
    const heading = /^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$/.exec(line);
    if (heading) {
      flush();
      out.push({ kind: 'heading', inlines: inlines(heading[1] ?? '', origin) });
      continue;
    }
    const item = LIST_ITEM.exec(line);
    if (item) {
      const ordered = item[2] !== undefined;
      if (para.length > 0 || (list && list.ordered !== ordered)) flush();
      list ??= { ordered, items: [] };
      list.items.push(item[3] ?? '');
      continue;
    }
    if (list && /^\s+\S/.test(line)) {
      // A line indented under an item continues it.
      list.items[list.items.length - 1] += ` ${line.trim()}`;
      continue;
    }
    if (list) flush();
    para.push(line.trim());
  }
  flush();
  return out;
}

/** The answer's text, rendered from `blocks` as text and links, never as HTML. */
@Component({
  selector: 'quader-agent-text',
  imports: [NgTemplateOutlet, RouterLink],
  template: `
    @for (b of parsed(); track $index) {
      @switch (b.kind) {
        @case ('p') {
          <p><ng-container *ngTemplateOutlet="line; context: { $implicit: b.inlines }" /></p>
        }
        @case ('heading') {
          <p class="agent-text-heading"><ng-container *ngTemplateOutlet="line; context: { $implicit: b.inlines }" /></p>
        }
        @case ('list') {
          @if (b.ordered) {
            <ol>
              @for (item of b.items; track $index) {
                <li><ng-container *ngTemplateOutlet="line; context: { $implicit: item }" /></li>
              }
            </ol>
          } @else {
            <ul>
              @for (item of b.items; track $index) {
                <li><ng-container *ngTemplateOutlet="line; context: { $implicit: item }" /></li>
              }
            </ul>
          }
        }
        @case ('code') {
          <pre translate="no"><code>{{ b.text }}</code></pre>
        }
      }
    }
    <ng-template #line let-parts>
      @for (part of asInlines(parts); track $index) {
        @switch (part.kind) {
          @case ('code') {
            <code translate="no">{{ part.text }}</code>
          }
          @case ('strong') {
            <strong>{{ part.text }}</strong>
          }
          @case ('em') {
            <em>{{ part.text }}</em>
          }
          @case ('route') {
            <a [routerLink]="routePath(part)" [queryParams]="routeQuery(part)">{{ part.text }}</a>
          }
          @case ('link') {
            <a class="external-link" [href]="linkHref(part)" target="_blank" rel="noopener noreferrer" translate="no">{{ part.text }}</a>
          }
          @default {<ng-container>{{ part.text }}</ng-container>}
        }
      }
    </ng-template>
  `,
  host: { class: 'agent-text' },
  styles: `
    :host {
      display: block;
      overflow-wrap: anywhere;
    }

    p,
    ul,
    ol,
    pre {
      margin: 0 0 var(--quader-space-2);
    }

    :is(p, ul, ol, pre):last-child {
      margin-block-end: 0;
    }

    ul,
    ol {
      padding-inline-start: var(--quader-space-5);
    }

    .agent-text-heading {
      font-weight: 600;
    }

    pre {
      padding: var(--quader-space-2) var(--quader-space-3);
      border-radius: var(--quader-radius-m);
      background: var(--quader-code-bg);
      color: var(--quader-code-fg);
      font-family: var(--quader-font-mono);
      font-size: 0.8125rem;
      white-space: pre-wrap;
    }

    code {
      font-family: var(--quader-font-mono);
      font-size: 0.875em;
    }

    a {
      color: var(--quader-link);
      text-underline-offset: 0.2em;
    }
  `,
})
export class AgentText {
  /** The Markdown of the answer. */
  readonly markdown = input.required<string>();
  protected readonly parsed = computed(() => blocks(this.markdown(), location.origin));

  protected asInlines(parts: unknown): readonly Inline[] {
    return parts as readonly Inline[];
  }

  protected routePath(part: Inline): string {
    return part.kind === 'route' ? (part.path.split(/[?#]/)[0] ?? '/') : '/';
  }

  protected routeQuery(part: Inline): Record<string, string> | null {
    if (part.kind !== 'route') return null;
    const q = part.path.split('#')[0]?.split('?')[1];
    return q ? Object.fromEntries(new URLSearchParams(q)) : null;
  }

  protected linkHref(part: Inline): string {
    return part.kind === 'link' ? part.href : '';
  }
}
