// After vi.resetModules(), load the API from the same registry as the code under test.
// In state tests, use vi.mocked(ctx.api.feedsApi.list).mockResolvedValue([]).
import { vi } from 'vitest';

const apiObjects = (module: Record<string, unknown>) =>
  Object.entries(module).flatMap(([name, value]) =>
    name.endsWith('Api') && typeof value === 'object' && value !== null
      ? [[name, value] as const]
      : []
  );

export const mockApiObjects = <T extends Record<string, unknown>>(
  actual: T
): T =>
  Object.assign(
    { ...actual },
    Object.fromEntries(
      apiObjects(actual).map(([name, api]) => [
        name,
        Object.fromEntries(
          Object.entries(api).map(([key, value]) => [
            key,
            typeof value === 'function' ? vi.fn() : value,
          ])
        ),
      ])
    )
  );

export const resetApiMocks = (module: Record<string, unknown>): void => {
  for (const [, api] of apiObjects(module)) {
    for (const value of Object.values(api)) {
      if (vi.isMockFunction(value)) value.mockReset();
    }
  }
};

export const loadApi = () => import('../../src/api');
