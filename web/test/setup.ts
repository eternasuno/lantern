import { beforeEach, vi } from 'vitest';
import { mockApiObjects, resetApiMocks } from './support/api-mock';

const mockedModules = new Map<string, Record<string, unknown>>();

const mockApiModule = <T extends Record<string, unknown>>(
  name: string,
  actual: T
): T => {
  const mocked = mockApiObjects(actual);
  mockedModules.set(name, mocked);

  return mocked;
};

vi.mock(import('../src/api/client'), async (importOriginal) =>
  mockApiModule('client', await importOriginal())
);
vi.mock(import('../src/api/feeds'), async (importOriginal) =>
  mockApiModule('feeds', await importOriginal())
);
vi.mock(import('../src/api/settings'), async (importOriginal) =>
  mockApiModule('settings', await importOriginal())
);

beforeEach(() => {
  for (const module of mockedModules.values()) resetApiMocks(module);
});

if (typeof window !== 'undefined') {
  window.matchMedia = (media): MediaQueryList => ({
    media,
    matches: true,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => true,
  });
}
