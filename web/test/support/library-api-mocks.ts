import { vi } from 'vitest';
import type { FeedItem } from '../../src/api';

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
