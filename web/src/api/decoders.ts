import type {
  ApiToken,
  Feed,
  FeedItem,
  FeedItemGroup,
  FeedItemOrder,
  FeedPreview,
  FeedUnreadCount,
  Folder,
  KindleSendRecord,
  KindleSends,
  OPMLImportResult,
  ReaderMode,
  SavedPage,
  SavedPageOrder,
  SavedPageUnreadCount,
  Session,
  Settings,
  SortOrder,
  UnreadCounts,
} from './types';
import { ApiError } from './types';
import { isServerHttpUrl } from './url';

type UnknownRecord = Record<string, unknown>;

export type TypeGuard<T> = (value: unknown) => value is T;

export type Decoder<T> = (payload: unknown, status: number) => T;

const isRecord = (value: unknown): value is UnknownRecord =>
  value !== null && typeof value === 'object' && !Array.isArray(value);

const isString = (value: unknown): value is string => typeof value === 'string';

const isNonEmptyString = (value: unknown): value is string =>
  isString(value) && value.trim().length > 0;

const isBoolean = (value: unknown): value is boolean =>
  typeof value === 'boolean';

const isFiniteNumber = (value: unknown): value is number =>
  Number.isFinite(value);

const UUID_V7 =
  /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

/**
 * Mirrors `domain.IsValidUUIDv7`: canonical lowercase RFC 4122 UUID, version 7, variant 8/9/a/b.
 * List snapshot and count boundaries are server-minted UUIDv7 values.
 */
export const isUuidV7 = (value: unknown): value is string =>
  isString(value) && UUID_V7.test(value);

const isOptionalString = (value: unknown): value is string | undefined =>
  value === undefined || typeof value === 'string';

const isOptionalRecord = (value: unknown): boolean =>
  value === undefined || isRecord(value);

const invalidResponse = (status: number): ApiError =>
  new ApiError('InvalidResponse', status);

export const decodeWith =
  <T>(guard: TypeGuard<T>): Decoder<T> =>
  (payload, status) => {
    if (!guard(payload)) {
      throw invalidResponse(status);
    }

    return payload;
  };

export const isArrayOf =
  <T>(guard: TypeGuard<T>): TypeGuard<Array<T>> =>
  (value): value is Array<T> =>
    Array.isArray(value) && value.every(guard);

export const decodeField =
  <T>(key: string, guard: TypeGuard<T>): Decoder<T> =>
  (payload, status) => {
    if (!isRecord(payload)) {
      throw invalidResponse(status);
    }

    const value = payload[key];
    if (!guard(value)) {
      throw invalidResponse(status);
    }

    return value;
  };

const isFeedItemGroup: TypeGuard<FeedItemGroup> = (
  value
): value is FeedItemGroup =>
  isRecord(value) && isUuidV7(value.feedId) && isArrayOf(isUuidV7)(value.ids);

const isFeedItemOrder: TypeGuard<FeedItemOrder> = (
  value
): value is FeedItemOrder =>
  isRecord(value) &&
  isUuidV7(value.boundary) &&
  isArrayOf(isFeedItemGroup)(value.groups);

export const decodeFeedItemOrder = decodeWith(isFeedItemOrder);

export const decodeSingleFeedOrder = decodeWith(
  (value): value is FeedItemOrder =>
    isFeedItemOrder(value) && value.groups.length <= 1
);

export const decodeSavedPageOrder = decodeWith(
  (value): value is SavedPageOrder =>
    isRecord(value) &&
    isUuidV7(value.boundary) &&
    isArrayOf(isUuidV7)(value.ids)
);

const decodeItems =
  <T>(guard: TypeGuard<T>): Decoder<{ items: Array<T> }> =>
  (payload, status) => ({
    items: decodeField('items', isArrayOf(guard))(payload, status),
  });

export const isNullable =
  <T>(guard: TypeGuard<T>): TypeGuard<T | null> =>
  (value): value is T | null =>
    value === null || guard(value);

export const isSession: TypeGuard<Session> = (value): value is Session =>
  isRecord(value) && isBoolean(value.authenticated);

export const isFolder: TypeGuard<Folder> = (value): value is Folder =>
  isRecord(value) && isString(value.id) && isString(value.name);

const isReaderMode = (value: unknown): value is ReaderMode =>
  value === 'default' || value === 'extracted';

const isSortOrder = (value: unknown): value is SortOrder =>
  value === 'newest' || value === 'oldest';

export const isFeed: TypeGuard<Feed> = (value): value is Feed =>
  isRecord(value) &&
  isString(value.id) &&
  isServerHttpUrl(value.url) &&
  isString(value.title) &&
  isOptionalString(value.folderId) &&
  isOptionalString(value.updatedAt) &&
  isFiniteNumber(value.failureCount) &&
  isOptionalString(value.lastError) &&
  (value.siteUrl === undefined || isServerHttpUrl(value.siteUrl)) &&
  (value.iconUrl === undefined || isServerHttpUrl(value.iconUrl)) &&
  isReaderMode(value.readerMode) &&
  isSortOrder(value.order);

const isFeedUnreadCount: TypeGuard<FeedUnreadCount> = (
  value
): value is FeedUnreadCount =>
  isRecord(value) && isString(value.feedId) && isFiniteNumber(value.count);

const isUnreadCounts: TypeGuard<UnreadCounts> = (
  value
): value is UnreadCounts =>
  isRecord(value) &&
  isArrayOf(isFeedUnreadCount)(value.items) &&
  isUuidV7(value.boundary);

const isSavedPageUnreadCount: TypeGuard<SavedPageUnreadCount> = (
  value
): value is SavedPageUnreadCount =>
  isRecord(value) && isFiniteNumber(value.count) && isUuidV7(value.boundary);

export const decodeUnreadCounts: Decoder<UnreadCounts> =
  decodeWith(isUnreadCounts);

export const decodeSavedPageUnreadCount: Decoder<SavedPageUnreadCount> =
  decodeWith(isSavedPageUnreadCount);

export const isFeedPreview: TypeGuard<FeedPreview> = (
  value
): value is FeedPreview =>
  isRecord(value) &&
  isServerHttpUrl(value.url) &&
  isString(value.title) &&
  isOptionalString(value.description) &&
  isArrayOf(isString)(value.titles);

export const isFeedItem: TypeGuard<FeedItem> = (value): value is FeedItem =>
  isRecord(value) &&
  isString(value.id) &&
  isString(value.feedId) &&
  (value.url === undefined || isServerHttpUrl(value.url)) &&
  isString(value.title) &&
  isOptionalString(value.description) &&
  isOptionalString(value.content) &&
  isOptionalString(value.extractedContent) &&
  isOptionalString(value.publishedAt) &&
  isBoolean(value.read);

export const isExtractedFeedItem: TypeGuard<FeedItem> = (
  value
): value is FeedItem =>
  isFeedItem(value) && isNonEmptyString(value.extractedContent);

export const isSavedPage: TypeGuard<SavedPage> = (value): value is SavedPage =>
  isRecord(value) &&
  isString(value.id) &&
  isServerHttpUrl(value.url) &&
  isString(value.title) &&
  isOptionalString(value.description) &&
  isString(value.content) &&
  isOptionalString(value.publishedAt) &&
  isBoolean(value.read);

export const decodeFeedItems = decodeItems(
  (value): value is FeedItem =>
    isFeedItem(value) && isUuidV7(value.id) && isUuidV7(value.feedId)
);

export const decodeSavedPages = decodeItems(
  (value): value is SavedPage => isSavedPage(value) && isUuidV7(value.id)
);

export const isOPMLImportResult: TypeGuard<OPMLImportResult> = (
  value
): value is OPMLImportResult =>
  isRecord(value) &&
  isFiniteNumber(value.importedFeeds) &&
  isFiniteNumber(value.skippedFeeds) &&
  isFiniteNumber(value.createdFolders);

export const decodeSettings: Decoder<Settings> = (payload, status) => {
  if (!isRecord(payload)) {
    throw invalidResponse(status);
  }

  const { browserless, smtp, kindle } = payload;
  if (!isOptionalRecord(browserless) || !isOptionalRecord(smtp)) {
    throw invalidResponse(status);
  }

  if (kindle !== undefined) {
    if (!isRecord(kindle) || !isOptionalRecord(kindle.schedule)) {
      throw invalidResponse(status);
    }
  }

  return payload as unknown as Settings;
};

const isApiToken = (value: unknown): value is ApiToken =>
  isRecord(value) &&
  isUuidV7(value.id) &&
  isString(value.name) &&
  isString(value.createdAt);

const tokenMetadata = ({ id, name, createdAt }: ApiToken): ApiToken => ({
  id,
  name,
  createdAt,
});

export const decodeApiTokens: Decoder<Array<ApiToken>> = (payload, status) =>
  decodeField('items', isArrayOf(isApiToken))(payload, status).map(
    tokenMetadata
  );

export const decodeCreatedApiToken: Decoder<{
  item: ApiToken;
  token: string;
}> = (payload, status) => ({
  item: tokenMetadata(decodeField('item', isApiToken)(payload, status)),
  token: decodeField('token', isNonEmptyString)(payload, status),
});

export const isKindleSendRecord: TypeGuard<KindleSendRecord> = (
  value
): value is KindleSendRecord => isRecord(value) && isUuidV7(value.id);

export const decodeKindleSends: Decoder<KindleSends> = (payload, status) => {
  if (
    !isRecord(payload) ||
    !isBoolean(payload.running) ||
    !isArrayOf(isKindleSendRecord)(payload.items)
  ) {
    throw invalidResponse(status);
  }

  return payload as unknown as KindleSends;
};
