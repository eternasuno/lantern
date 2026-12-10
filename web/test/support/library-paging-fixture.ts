import { vi } from 'vitest';
import {
  type createStateTestContext,
  makePage,
  savedOrder,
  uuid,
} from './state-fixture';

export const pages = Array.from({ length: 450 }, (_, index) =>
  makePage({ id: uuid(450 - index) })
);
export const ids = pages.map(({ id }) => id);
export const boundary = uuid(2000);

export const loadLater = async (
  ctx: ReturnType<typeof createStateTestContext>
): Promise<void> => {
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder(pages, boundary)
  );
  await ctx.state.loadScopeFirstPage({ kind: 'later' }, true);
};
