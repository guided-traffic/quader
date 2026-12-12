import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { OllamaApi, OllamaRemoteKey } from '../../api/ollama-api';
import { ApiError } from '../../api/problem';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { HashDetails, fingerprintFact, fingerprintsOf } from '../../shared/ui/hash-details';
import { Loading } from '../../shared/ui/loading';

/** Where the remote's key is added upstream (formats/ollama.md R-OLL-011): ollama.com's key settings for its registry, else a sentence. */
export function remoteKeyWhere(upstream: string): { readonly link: string | null; readonly text: string } {
  const host = URL.canParse(upstream) ? new URL(upstream).hostname.toLowerCase() : '';
  if (host === 'registry.ollama.ai' || host === 'ollama.com' || host.endsWith('.ollama.com')) {
    return {
      link: 'https://ollama.com/settings/keys',
      text: $localize`:@@ollama.remote-key.where-ollama:Add it to your account at ollama.com, under Settings, Keys, to pull your private models there.`,
    };
  }
  if (host === 'huggingface.co' || host === 'hf.co') {
    return {
      link: null,
      text: $localize`:@@ollama.remote-key.where-hf:Hugging Face's Ollama view does not take this key: the remote reads the Hub's public models, a private one is not read.`,
    };
  }
  return {
    link: null,
    text: $localize`:@@ollama.remote-key.where-other:Add it where the upstream registers Ollama keys, at another Quader under User settings, Ollama keys of the user it pulls as.`,
  };
}

/**
 * The remote's own key on its settings (formats/ollama.md R-OLL-011, R-OLL-019): the public half of the ed25519 key the remote signs its
 * token requests with, as one line with its copy action, and the sentence of where it is added upstream to read private models there.
 * Nothing of it is secret; its fingerprint is a detail behind the button (R-UI-283).
 */
@Component({
  selector: 'quader-ollama-remote-key',
  imports: [CopyButton, ErrorNotice, HashDetails, Loading],
  template: `
    <section class="remote-key" aria-labelledby="ollama-remote-key-heading" data-testid="ollama-remote-key">
      <h3 id="ollama-remote-key-heading" i18n="@@ollama.remote-key.heading">The remote's Ollama key</h3>
      @if (failure(); as e) {
        <quader-error-notice [error]="e" (retry)="read()" />
      } @else if (key(); as k) {
        <p class="hint">
          {{ where().text }}
          @if (where().link; as href) {
            &ngsp;<a [href]="href" target="_blank" rel="noopener noreferrer" translate="no">{{ href }}</a>
          }
        </p>
        <div class="key-line">
          <code translate="no">{{ k.publicKey }}</code>
          <quader-copy-button class="on-line" [value]="k.publicKey" [label]="copyLabel" />
          <quader-hash-details [hashes]="[fingerprint(k.fingerprint)]" [label]="fingerprintsLabel" />
        </div>
      } @else {
        <quader-loading i18n="@@ollama.remote-key.loading">Loading the remote's key.</quader-loading>
      }
    </section>
  `,
  styles: `
    .remote-key {
      margin-block: var(--quader-space-4) 0;
    }
    h3 {
      margin-block: 0 var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .hint {
      margin-block: 0 var(--quader-space-2);
      color: var(--quader-text-muted);
    }
    /* The key and its buttons on one line; a key that wraps at 390 px breaks inside itself and keeps the buttons on its first line. */
    .key-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    code {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    quader-copy-button,
    quader-hash-details {
      flex: none;
    }
  `,
})
export class OllamaRemoteKeyBlock {
  /** The remote's qualified name, `<project>/<key>`. */
  readonly repository = input.required<string>();
  /** The remote's upstream URL, which names where the key is added. */
  readonly upstream = input('');

  private readonly api = inject(OllamaApi);
  protected readonly key = signal<OllamaRemoteKey | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly where = computed(() => remoteKeyWhere(this.upstream()));
  protected readonly copyLabel = $localize`:@@ollama.remote-key.copy:Copy public key`;
  protected readonly fingerprintsLabel = fingerprintsOf($localize`:@@ollama.remote-key.name:the remote's key`);
  protected readonly fingerprint = fingerprintFact;

  constructor() {
    effect(() => {
      this.repository();
      untracked(() => this.read());
    });
  }

  protected read(): void {
    this.api.remoteKey(this.repository()).then(
      (k) => {
        this.failure.set(null);
        this.key.set(k);
      },
      (e: unknown) => this.failure.set(asApiError(e)),
    );
  }
}
