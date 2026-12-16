import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { describe, expect, it } from 'vitest';
import { AgentTrail, MAX_TRAIL } from './agent-trail';

@Component({ template: '' })
class Screen {}

function setUp(): { router: Router; trail: AgentTrail } {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([
        { path: 'projects', title: 'Projects', component: Screen },
        { path: 'projects/:project', title: 'Repositories', component: Screen },
        { path: 'page/:n', title: 'Page', component: Screen },
      ]),
    ],
  });
  const trail = TestBed.inject(AgentTrail);
  return { router: TestBed.inject(Router), trail };
}

describe('The views opened since the previous turn (R-AGENT-002)', () => {
  it('R-AGENT-002 lists the views opened before the current one, oldest first, once each turn, a query alone not as a new view', async () => {
    const { router, trail } = setUp();
    await router.navigateByUrl('/projects');
    await router.navigateByUrl('/projects?q=web');
    await router.navigateByUrl('/projects/web');
    await router.navigateByUrl('/projects/web?tab=members');
    expect(trail.title()).toBe('Repositories');
    expect(trail.take()).toEqual([{ path: '/projects', title: 'Projects' }]);
    // The next turn starts from the current view: nothing was opened since.
    expect(trail.take()).toEqual([]);
    await router.navigateByUrl('/projects');
    expect(trail.take()).toEqual([{ path: '/projects/web', title: 'Repositories' }]);
  });

  it(`R-AGENT-002 keeps the last ${MAX_TRAIL} views, and a change of the caller clears it`, async () => {
    const { router, trail } = setUp();
    for (let n = 1; n <= 15; n++) await router.navigateByUrl(`/page/${n}`);
    const taken = trail.take();
    expect(taken).toHaveLength(MAX_TRAIL);
    expect(taken[0]).toEqual({ path: '/page/5', title: 'Page' });
    expect(taken.at(-1)).toEqual({ path: '/page/14', title: 'Page' });
    await router.navigateByUrl('/projects');
    trail.clear();
    await router.navigateByUrl('/projects/web');
    expect(trail.take()).toEqual([]);
  });
});
