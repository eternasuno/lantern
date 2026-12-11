import { FETCH_TIMEOUT_MS, UPLOAD_TIMEOUT_MS } from './deadline';
import {
  decodeFeedItemOrder,
  decodeFeedItems,
  decodeField,
  decodeSingleFeedOrder,
  decodeUnreadCounts,
  decodeWith,
  isArrayOf,
  isExtractedFeedItem,
  isFeed,
  isFeedItem,
  isFeedPreview,
  isNullable,
  isOPMLImportResult,
} from './decoders';
import { item, itemsByIds, request, requestNoContent } from './request';
import type {
  Feed,
  FeedCreateInput,
  FeedItem,
  FeedPreview,
  OPMLImportResult,
  OrderParams,
  RequestCallOptions,
  SortOrder,
  UnreadCounts,
} from './types';

export const feedsApi = {
  exportOpmlUrl: '/api/opml',
  list: (): Promise<Array<Feed>> =>
    request('/api/feeds', decodeField('items', isArrayOf(isFeed))),
  preview: (url: string): Promise<FeedPreview> =>
    request('/api/feeds/preview', decodeField('preview', isFeedPreview), {
      timeoutMs: FETCH_TIMEOUT_MS,
      method: 'POST',
      body: { url },
    }),
  create: (input: FeedCreateInput): Promise<Feed> =>
    item('/api/feeds', isFeed, { method: 'POST', body: input }),
  remove: (id: string): Promise<void> =>
    requestNoContent(`/api/feeds/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  refresh: (id: string): Promise<void> =>
    requestNoContent(
      `/api/feeds/${encodeURIComponent(id)}/refresh`,
      {
        method: 'POST',
      },
      202
    ),
  setReaderMode: (id: string, readerMode: Feed['readerMode']): Promise<void> =>
    requestNoContent(`/api/feeds/${encodeURIComponent(id)}/reader-mode`, {
      method: 'PUT',
      body: { readerMode },
    }),
  setOrder: (id: string, order: SortOrder): Promise<void> =>
    requestNoContent(`/api/feeds/${encodeURIComponent(id)}/order`, {
      method: 'PUT',
      body: { order },
    }),
  moveToFolder: (id: string, folderId: string | null): Promise<void> =>
    requestNoContent(`/api/feeds/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { folderId },
    }),
  unreadCounts: (): Promise<UnreadCounts> =>
    request('/api/feeds/unread-counts', decodeUnreadCounts),
  markAllRead: (id: string, before: string): Promise<void> =>
    requestNoContent(`/api/feeds/${encodeURIComponent(id)}/read-all`, {
      method: 'POST',
      body: { before },
    }),
  itemsOrder: (id: string, params: OrderParams & { order?: SortOrder } = {}) =>
    request(
      `/api/feeds/${encodeURIComponent(id)}/items/order`,
      decodeSingleFeedOrder,
      { params }
    ),
  importOpml: (file: File): Promise<OPMLImportResult> => {
    const form = new FormData();
    form.append('file', file);

    return request('/api/opml', decodeWith(isOPMLImportResult), {
      timeoutMs: UPLOAD_TIMEOUT_MS,
      method: 'POST',
      rawBody: form,
    });
  },
};

export const feedItemsApi = {
  order: (params: OrderParams = {}) =>
    request('/api/feed-items/order', decodeFeedItemOrder, { params }),
  byIds: (ids: ReadonlyArray<string>, options?: RequestCallOptions) =>
    itemsByIds('/api/feed-items', decodeFeedItems, ids, options),
  getById: (id: string): Promise<FeedItem | null> =>
    item(`/api/feed-items/${encodeURIComponent(id)}`, isNullable(isFeedItem)),
  setRead: (id: string, read: boolean): Promise<void> =>
    requestNoContent(`/api/feed-items/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { read },
    }),
  markIdsRead: (ids: ReadonlyArray<string>): Promise<void> =>
    requestNoContent('/api/feed-items/read', {
      method: 'POST',
      body: { ids },
    }),
  markAllRead: (before: string): Promise<void> =>
    requestNoContent('/api/feed-items/read-all', {
      method: 'POST',
      body: { before },
    }),
  extract: (id: string): Promise<FeedItem> =>
    item(
      `/api/feed-items/${encodeURIComponent(id)}/extract`,
      isExtractedFeedItem,
      {
        timeoutMs: FETCH_TIMEOUT_MS,
        method: 'POST',
      }
    ),
};
