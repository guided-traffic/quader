import { Component, computed, input } from '@angular/core';
import { kindWord } from './image-facts';

/**
 * The mark of an OCI artifact that is a model in a list of packages (api-and-ui.md R-UI-287, formats/oci.md R-OCI-047): a plain badge
 * **Model** after the name, from the kind of its latest version, so that a list tells a model from an image. An image, what a registry
 * holds most, carries none; nothing renders for any other format or kind.
 */
@Component({
  selector: 'quader-kind-mark',
  template: `
    @if (word(); as w) {
      <span class="badge" data-testid="kind-mark" [attr.title]="title">{{ w }}</span>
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

  protected readonly word = computed(() => (this.format() === 'oci' && this.kind() === 'model' ? kindWord('model') : null));
  protected readonly title = $localize`:@@pkg.kind-mark.model-title:A model, not a container image.`;
}
