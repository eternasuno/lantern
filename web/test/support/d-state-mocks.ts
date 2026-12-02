import { vi } from 'vitest';
import type { loadApi } from './api-mock';
import { type SidebarSnapshotOptions, uuid } from './state-fixture';

export const deferResult = <Args extends Array<unknown>, Result>(
  method: (...args: Args) => Promise<Result>
) => {
  const pending = Promise.withResolvers<Result>();
  vi.mocked(method).mockReturnValueOnce(pending.promise);

  return pending;
};

export const deferSidebar = (
  api: Awaited<ReturnType<typeof loadApi>>,
  options: SidebarSnapshotOptions
) => {
  const pending = Promise.withResolvers<void>();
  const boundary = uuid(0);
  vi.mocked(api.feedsApi.list).mockImplementationOnce(async () => {
    await pending.promise;

    return options.feeds ?? [];
  });
  vi.mocked(api.foldersApi.list).mockImplementationOnce(async () => {
    await pending.promise;

    return options.folders ?? [];
  });
  vi.mocked(api.feedsApi.unreadCounts).mockImplementationOnce(async () => {
    await pending.promise;

    return { items: options.counts ?? [], boundary };
  });
  vi.mocked(api.savedPagesApi.unreadCount).mockImplementationOnce(async () => {
    await pending.promise;

    return { count: options.saved ?? 0, boundary };
  });

  return pending;
};
