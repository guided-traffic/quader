import { Component, computed, input } from '@angular/core';
import { kindWord } from './image-facts';

/** The kinds that carry a mark. */
const MARKED = new Set(['model', 'build-cache', 'wasm']);

/**
 * The mark of an OCI artifact that is no image in a list of packages (api-and-ui.md R-UI-287, formats/oci.md R-OCI-047, R-OCI-053,
 * R-OCI-054): a plain badge **Model**, **Build cache** or **WebAssembly** after the name, from the kind of its latest version, so that a
 * list tells them from an image. An image, what a registry holds most, carries none; nothing renders for any other format or kind.
 */
@Component({
  selector: 'quader-kind-mark',
  template: `
    @if (word(); as w) {
      <span class="badge" data-testid="kind-mark" [attr.title]="title()">{{ w }}</span>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class KindMark {
  readonly format = input<string>('');
  /** The kind of the latest version as the list answers it (`kind` of a package summary). */
  readonly kind = input<string | null | undefined>(null);

  protected readonly word = computed(() => {
    const k = this.kind() ?? '';
    return this.format() === 'oci' && MARKED.has(k) ? kindWord(k) : null;
  });
  protected readonly title = computed(() => {
    switch (this.kind()) {
      case 'build-cache':
        return $localize`:@@pkg.kind-mark.build-cache-title:A build cache, not a container image.`;
      case 'wasm':
        return $localize`:@@pkg.kind-mark.wasm-title:A WebAssembly component or module, not a container image.`;
      default:
        return $localize`:@@pkg.kind-mark.model-title:A model, not a container image.`;
    }
  });
}
