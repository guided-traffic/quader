import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { settle } from '../../testing/screen';
import { kindWord } from './image-facts';
import { KindMark } from './kind-mark';
import { wasmOf, wasmWord } from './wasm-facts';

const DIGEST = 'sha256:' + 'a'.repeat(64);

/** A component's metadata as the view API sends it: the config wkg wrote, read by the server (formats/oci.md R-OCI-054). */
function component(wasm: Record<string, unknown>): Record<string, unknown> {
  return { kind: 'wasm', digest: DIGEST, configs: { [DIGEST]: { kind: 'wasm', wasm } } };
}

describe('A WebAssembly component is shown as one (formats/oci.md R-OCI-054)', () => {
  it("R-OCI-054 a component's world, platform, author, time and interfaces; a module is named a module", () => {
    const w = wasmOf(
      component({
        created: '2026-12-12T22:30:00Z',
        author: 'wkg 0.16.3',
        architecture: 'wasm',
        os: 'wasip2',
        component: true,
        target: 'example:greeter/greeter@0.1.0',
        exports: ['example:greeter/greet@0.1.0'],
        imports: ['example:greeter/logging@0.1.0', 'wasi:io/streams@0.2.0'],
        omitted: { other: 3 },
      }),
    )!;
    expect(w.facts).toEqual([
      ['World', 'example:greeter/greeter@0.1.0'],
      ['Platform', 'wasip2 / wasm'],
      ['Author', 'wkg 0.16.3'],
    ]);
    expect([w.component, w.created, w.exports, w.imports, w.omitted]).toEqual([
      true,
      '2026-12-12T22:30:00Z',
      ['example:greeter/greet@0.1.0'],
      ['example:greeter/logging@0.1.0', 'wasi:io/streams@0.2.0'],
      3,
    ]);
    expect(wasmWord(w.component)).toBe('WebAssembly component');
    // A core module names no world and no interface, whatever its `os` (wkg writes wasip2); a time that is no time is left out.
    const m = wasmOf(component({ architecture: 'wasm', os: 'wasip2', created: 'yesterday' }))!;
    expect([wasmWord(m.component), m.created, m.facts]).toEqual(['WebAssembly module', '', [['Platform', 'wasip2 / wasm']]]);
    expect(kindWord('wasm')).toBe('WebAssembly');
  });

  it('R-OCI-054 no facts for another kind or for a config the reader may not see', () => {
    expect(wasmOf({ ...component({ os: 'wasip2' }), kind: 'image' })).toBeNull();
    expect(wasmOf({ kind: 'wasm', digest: DIGEST })).toBeNull();
  });

  @Component({ imports: [KindMark], template: `<quader-kind-mark [format]="'oci'" [kind]="kind()" />` })
  class Host {
    readonly kind = signal<string | null>('build-cache');
  }

  it('R-OCI-053 R-OCI-054 a list marks a build cache and a WebAssembly artifact, so that neither passes for an image', async () => {
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    const mark = (): HTMLElement | null => (fixture.nativeElement as HTMLElement).querySelector('[data-testid="kind-mark"]');
    expect([mark()?.textContent?.trim(), mark()?.title]).toEqual(['Build cache', 'A build cache, not a container image.']);
    fixture.componentInstance.kind.set('wasm');
    await settle(fixture);
    expect(mark()?.textContent?.trim()).toBe('WebAssembly');
  });
});
