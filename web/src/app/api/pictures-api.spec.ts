import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { ApiClient } from './client';
import { HttpPicturesApi } from './pictures-api';

describe('The icons of projects and repositories over HTTP (R-API-055)', () => {
  it('R-UI-051 each owner has its own address; an image goes with its cut in the query, a new cut alone with the ETag', async () => {
    const calls: unknown[][] = [];
    const record = (method: string, answer: object) => vi.fn(async (...args: unknown[]) => (calls.push([method, ...args]), answer));
    const icon = { url: '/api/v1/avatars/a1', cut: { zoom: 2, x: 0.5, y: 0.25 }, width: 640, height: 480 };
    const image = new Blob([new Uint8Array(4)], { type: 'image/png' });
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ApiClient,
          useValue: {
            getJson: record('get', { body: icon, etag: '"3"' }),
            getBlob: record('blob', { body: image }),
            putBlob: record('put', { body: icon }),
            patch: record('patch', { body: icon }),
            delete: record('delete', {}),
          },
        },
      ],
    });
    const api = TestBed.runInInjectionContext(() => new HttpPicturesApi());
    const project = api.project('web');
    const repository = api.repository('web/npm-release');
    expect(await project.read()).toEqual({ value: icon, etag: '"3"' });
    expect(await project.source()).toBe(image);
    expect(await project.set(image, icon.cut)).toBe(icon);
    expect(await repository.recut(icon.cut, '"3"')).toBe(icon);
    await repository.remove();
    expect(calls).toEqual([
      ['get', '/api/v1/projects/web/avatar'],
      ['blob', '/api/v1/projects/web/avatar/source'],
      ['put', '/api/v1/projects/web/avatar', image, icon.cut],
      ['patch', '/api/v1/projects/web/repositories/npm-release/avatar', { cut: icon.cut }, '"3"'],
      ['delete', '/api/v1/projects/web/repositories/npm-release/avatar'],
    ]);
  });
});
