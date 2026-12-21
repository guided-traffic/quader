import { ends } from './drawer';

const timed = (endTime: number): Pick<Animation, 'effect'> =>
  ({ effect: { getComputedTiming: () => ({ endTime }) } as unknown as AnimationEffect });

describe('The drawer waits for its slide', () => {
  it('Q-UI-2522 waits for a motion that ends, not for a progress bar\'s stripe that repeats without end', () => {
    expect(ends(timed(200))).toBe(true);
    expect(ends(timed(Infinity))).toBe(false);
    expect(ends({ effect: null })).toBe(true);
  });
});
