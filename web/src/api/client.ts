import { FETCH_TIMEOUT_MS } from './deadline';
import {
  decodeFeedItemOrder,
  decodeField,
  decodeSavedPageOrder,
  decodeSavedPages,
  decodeSavedPageUnreadCount,
  decodeWith,
  isArrayOf,
  isFolder,
  isNullable,
  isSavedPage,
  isSession,
} from './decoders';
import { item, itemsByIds, request, requestNoContent } from './request';
import type {
  Folder,
  OrderParams,
  RequestCallOptions,
  SavedPage,
  SavedPageUnreadCount,
  Session,
} from './types';

export { onUnauthorized } from './request';

export const authApi = {
  getSession: (): Promise<Session> =>
    request('/api/auth/session', decodeWith(isSession)),
  login: (password: string): Promise<void> =>
    requestNoContent('/api/auth/login', {
      method: 'POST',
      body: { password },
      login: true,
    }),
  logout: (): Promise<void> =>
    requestNoContent('/api/auth/logout', { method: 'POST' }),
};

export const savedPagesApi = {
  order: (params: OrderParams = {}) =>
    request('/api/saved-pages/order', decodeSavedPageOrder, { params }),
  byIds: (ids: ReadonlyArray<string>, options?: RequestCallOptions) =>
    itemsByIds('/api/saved-pages', decodeSavedPages, ids, options),
  unreadCount: (): Promise<SavedPageUnreadCount> =>
    request('/api/saved-pages/unread-count', decodeSavedPageUnreadCount),
  getById: (id: string): Promise<SavedPage | null> =>
    item(`/api/saved-pages/${encodeURIComponent(id)}`, isNullable(isSavedPage)),
  create: (url: string): Promise<SavedPage> =>
    item('/api/saved-pages', isSavedPage, {
      timeoutMs: FETCH_TIMEOUT_MS,
      method: 'POST',
      body: { url },
    }),
  saveFeedItem: (id: string): Promise<SavedPage> =>
    item(`/api/feed-items/${encodeURIComponent(id)}/save`, isSavedPage, {
      timeoutMs: FETCH_TIMEOUT_MS,
      method: 'POST',
    }),
  setRead: (id: string, read: boolean): Promise<void> =>
    requestNoContent(`/api/saved-pages/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { read },
    }),
  markIdsRead: (ids: ReadonlyArray<string>): Promise<void> =>
    requestNoContent('/api/saved-pages/read', {
      method: 'POST',
      body: { ids },
    }),
  markAllRead: (before: string): Promise<void> =>
    requestNoContent('/api/saved-pages/read-all', {
      method: 'POST',
      body: { before },
    }),
  remove: (id: string): Promise<void> =>
    requestNoContent(`/api/saved-pages/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
};

export const foldersApi = {
  list: (): Promise<Array<Folder>> =>
    request('/api/folders', decodeField('items', isArrayOf(isFolder))),
  create: (name: string): Promise<Folder> =>
    item('/api/folders', isFolder, {
      method: 'POST',
      body: { name },
    }),
  rename: (id: string, name: string): Promise<void> =>
    requestNoContent(`/api/folders/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { name },
    }),
  remove: (id: string): Promise<void> =>
    requestNoContent(`/api/folders/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  markAllRead: (id: string, before: string): Promise<void> =>
    requestNoContent(`/api/folders/${encodeURIComponent(id)}/read-all`, {
      method: 'POST',
      body: { before },
    }),
  itemsOrder: (id: string, params: OrderParams = {}) =>
    request(
      `/api/folders/${encodeURIComponent(id)}/items/order`,
      decodeFeedItemOrder,
      { params }
    ),
};
