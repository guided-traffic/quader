import { TestBed } from '@angular/core/testing';
import { ApiError } from '../api/problem';
import { SystemApi } from '../api/system-api';
import { FakeSystemApi, provideFakeApis } from '../api/testing/fakes';
import { FACTORY_THEME } from '../shared/theme';
import { ThemeStore } from './theme-store';

function setup(painted: string | null) {
  const root = document.documentElement;
  if (painted === null) root.removeAttribute('data-theme');
  else root.setAttribute('data-theme', painted);
  TestBed.configureTestingModule({ providers: [...provideFakeApis()] });
  return { store: TestBed.inject(ThemeStore), api: TestBed.inject(SystemApi) as FakeSystemApi, root };
}

const shown = (): string | null => {
  TestBed.tick();
  return document.documentElement.getAttribute('data-theme');
};

describe('ThemeStore', () => {
  afterEach(() => document.documentElement.removeAttribute('data-theme'));

  it('R-UI-293 the theme the server painted first stands until the reader\'s choice is known, then the choice shows', async () => {
    const { store, api } = setup('cold');
    api.themeResult = { theme: 'warm', declared: false };
    await store.refresh();
    expect(store.installation()).toBe('warm');
    expect(shown()).toBe('cold');
    store.adoptOwn('cold');
    expect(shown()).toBe('cold');
    store.adoptOwn(null);
    expect(shown()).toBe('warm');
  });

  it('R-UI-294 without a choice of their own the reader sees the installation\'s theme, and a change of it in place', async () => {
    const { store, api } = setup('warm');
    store.adoptOwn(null);
    expect(shown()).toBe('warm');
    api.themeResult = { theme: 'cold', declared: true };
    await store.refresh();
    expect(shown()).toBe('cold');
    store.adoptInstallation('warm');
    expect(shown()).toBe('warm');
  });

  it('R-UI-294 a page the dev server served without the server\'s theme, an unknown value and a failed read keep the factory theme', async () => {
    const { store, api } = setup('QUADER_THEME');
    expect(store.theme()).toBe(FACTORY_THEME);
    expect(shown()).toBe('warm');
    store.adoptOwn('dark');
    expect(store.own()).toBeNull();
    api.themeResult = new ApiError(503, null, null);
    await store.refresh();
    expect(shown()).toBe('warm');
  });
});
