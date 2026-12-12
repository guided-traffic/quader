import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { settle } from '../../testing/screen';
import { KindMark } from './kind-mark';
import { modelFactsOf } from './model-facts';

describe('A model is shown as a model (api-and-ui.md R-UI-287)', () => {
  it('R-UI-287 the plain path shows the four facts the format marks plain, in their order; Details the rest', () => {
    const f = modelFactsOf({
      modelFacts: [
        { key: 'parameters', value: '361.82 M', plain: true },
        { key: 'quantization', value: 'IQ2_XXS/Q4_K_M', plain: true },
        { key: 'format', value: 'gguf', plain: true },
        { key: 'architecture', value: 'llama', plain: true },
        { key: 'contextSize', value: '8192' },
        { key: 'toolUsage', value: 'true' },
        { key: 'created', value: '2025-05-01T12:00:00Z' },
        { key: 'somethingNew', value: 'x' },
      ],
    })!;
    expect(f.plain.map((x) => [x.label, x.value])).toEqual([
      ['Parameters', '361.82 M'],
      ['Quantization', 'IQ2_XXS/Q4_K_M'],
      ['Format', 'GGUF'],
      ['Architecture', 'llama'],
    ]);
    expect(f.details.map((x) => [x.label, x.value, x.numeric, x.time])).toEqual([
      ['Context size', '8192', true, false],
      ['Tool use', 'Yes', false, false],
      ['Created', '2025-05-01T12:00:00Z', false, true],
      ['somethingNew', 'x', false, false],
    ]);
  });

  it('R-UI-287 a fact the model does not name is left out, never shown empty; no facts is no block', () => {
    const f = modelFactsOf({
      modelFacts: [
        { key: 'parameters', value: '8b', plain: true },
        { key: 'quantization', value: '  ', plain: true },
        { key: 'format', value: 'safetensors', plain: true },
        { key: '', value: 'x' },
        'broken',
      ],
    })!;
    expect(f.plain.map((x) => x.value)).toEqual(['8b', 'safetensors']);
    expect(f.details).toEqual([]);
    expect(modelFactsOf({ modelFacts: [] })).toBeNull();
    // A reader who may not read the config gets no member at all (formats/oci.md R-OCI-048).
    expect(modelFactsOf({ kind: 'model' })).toBeNull();
    expect(modelFactsOf(undefined)).toBeNull();
  });

  it('R-UI-287 at most four facts stand on the plain path', () => {
    const plain = ['a', 'b', 'c', 'd', 'e'].map((key) => ({ key, value: key, plain: true }));
    const f = modelFactsOf({ modelFacts: plain })!;
    expect(f.plain.map((x) => x.key)).toEqual(['a', 'b', 'c', 'd']);
    expect(f.details.map((x) => x.key)).toEqual(['e']);
  });

  @Component({ imports: [KindMark], template: `<quader-kind-mark [format]="format()" [kind]="kind()" />` })
  class Host {
    readonly format = signal('oci');
    readonly kind = signal<string | null>('model');
  }

  it('R-UI-287 a list marks an OCI model as a model, an image and any other format not', async () => {
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('[data-testid="kind-mark"]')?.textContent?.trim()).toBe('Model');
    fixture.componentInstance.kind.set('image');
    await settle(fixture);
    expect(el.querySelector('[data-testid="kind-mark"]')).toBeNull();
    fixture.componentInstance.kind.set('model');
    fixture.componentInstance.format.set('huggingface');
    await settle(fixture);
    expect(el.querySelector('[data-testid="kind-mark"]')).toBeNull();
  });
});
