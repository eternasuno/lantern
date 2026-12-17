import { vi } from 'vitest';
import type { SavedPage } from '../../src/api';
import type { createStateTestContext } from './state-fixture';
import { loadWindowedScope, savedOrder } from './state-fixture';

type StateTestContext = ReturnType<typeof createStateTestContext>;

export const loadLater = async (
  ctx: StateTestContext,
  items: Array<SavedPage>,
  boundary: string
): Promise<void> => {
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder(items, boundary)
  );
  if (items.length > 0) {
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({ items });
  }

  await loadWindowedScope(ctx.state, { kind: 'later' }, false);
  ctx.solid.flush();
};
