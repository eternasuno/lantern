import { vi } from 'vitest';
import type { FeedItem } from '../../src/api';

export const deferApiResult = <Args extends Array<unknown>, Result>(
  method: (...args: Args) => Promise<Result>
) => {
  const pending = Promise.withResolvers<Result>();
  vi.mocked(method).mockReturnValueOnce(pending.promise);

  return pending;
};

export const queueFeedBatches = (
  byIds: typeof import('../../src/api').feedItemsApi.byIds,
  items: ReadonlyArray<FeedItem>
): void => {
  for (let offset = 0; offset < items.length; offset += 200) {
    vi.mocked(byIds).mockResolvedValueOnce({
      items: items.slice(offset, offset + 200),
    });
  }
};
