import { vi } from 'vitest';
import type { loadApi } from './api-mock';
import { type SidebarSnapshotOptions, uuid } from './state-fixture';

export const queueDeferredSidebar = (
  api: Awaited<ReturnType<typeof loadApi>>,
  options: SidebarSnapshotOptions
) => {
  const round = Promise.withResolvers<void>();
  const boundary = uuid(0);

  vi.mocked(api.feedsApi.list).mockImplementationOnce(async () => {
    await round.promise;
    return options.feeds ?? [];
  });
  vi.mocked(api.foldersApi.list).mockImplementationOnce(async () => {
    await round.promise;
    return options.folders ?? [];
  });
  vi.mocked(api.feedsApi.unreadCounts).mockImplementationOnce(async () => {
    await round.promise;
    return { items: options.counts ?? [], boundary };
  });
  vi.mocked(api.savedPagesApi.unreadCount).mockImplementationOnce(async () => {
    await round.promise;
    return { count: options.saved ?? 0, boundary };
  });

  return round;
};
