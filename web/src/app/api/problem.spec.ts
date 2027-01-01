import { ApiError } from './problem';

/** A refusal of the pointers, each with itself as its server's sentence. */
function refusal(...pointers: string[]): ApiError {
  const errors = pointers.map((pointer) => ({ pointer, code: 'invalid_value' as const, reason: 'host' as const, detail: pointer }));
  return new ApiError(422, { code: 'validation_failed', errors }, null);
}

/** Where each refusal stands now, by the place it had in the answer. */
const places = (e: ApiError) => Object.fromEntries([...e.fieldErrors].map(([at, f]) => [f.detail, f.pointer === at ? at : `${at} but ${f.pointer}`]));

describe('The corrections of a refused answer (R-UI-044)', () => {
  it('R-UI-044 a removed row takes its refusal with it, and those below move up, also after a corrected row and twice in one list', () => {
    const e = refusal('/hosts', '/hosts/0/pattern', '/hosts/1', '/hosts/2/pattern', '/hosts/10/pattern', '/hosts2/5', '/url');
    e.settle('/hosts/2/pattern');
    e.removeRow('/hosts', 1);
    expect(places(e)).toEqual({ '/hosts/0/pattern': '/hosts/0/pattern', '/hosts/10/pattern': '/hosts/9/pattern', '/hosts2/5': '/hosts2/5', '/url': '/url' });
    expect(['/hosts', '/hosts/0/pattern', '/hosts/1/pattern', '/hosts/9/pattern'].map((p) => e.settled(p))).toEqual([true, false, true, false]);
    e.removeRow('/hosts', 0);
    expect(places(e)).toEqual({ '/hosts/10/pattern': '/hosts/8/pattern', '/hosts2/5': '/hosts2/5', '/url': '/url' });
    e.settle('/hosts/8');
    expect(places(e)).toEqual({ '/hosts2/5': '/hosts2/5', '/url': '/url' });
    expect(e.refusedFields.size).toBe(7);
  });
});
