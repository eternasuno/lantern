# Saved Pages (`稍后阅读`)

Independent read-later pages added via URL (in the app or through the external API, `EX-SAVE-1`), or copied from a feed item.

## Rules

- `SP-ID-1`: Saved pages are unique per normalized URL (`CM-URL`). Saving a feed item copies its metadata/content into a new unread saved page; subsequent edits, retention pruning, or unsubscribing on the feed side never affect the saved page.
- `SP-ADD-1`: Adding a URL checks duplicates by normalized URL before fetching (`CM-FETCH-1`). No save entry point navigates. On duplicate (`409 SavedPageAlreadyExists`), every in-app entry point (dialog, feed item) shows toast `该文章已在稍后阅读中` instead of an error and stays where it is.
- `SP-ADD-2`: Stored `url` is the submitted normalized URL (not a redirect target). Fetch/extract failure or empty content saves nothing.
- `SP-SAVE-1`: Saving a feed item reuses `extractedContent`, else feed `content`, and fetches (`CM-FETCH-1`) only when the item has neither. Missing item fails `404 FeedItemNotFound`; an item without a URL fails `400 FeedItemUrlMissing` (saved pages require a URL).
- `SP-LIST-1`: The saved-page snapshot is a flat list of IDs in `id DESC` order (`CM-PAGE-1`). In an active `稍后阅读` list, prepend the newly saved page’s ID, deduplicate by ID, and cache its record.
- `SP-LIMIT-1`: At most `10000` saved pages. Creating a page beyond the cap fails with `400 SavedPageLimitExceeded` across all save entry points. A duplicate URL takes precedence (`SP-ADD-1`). Existing pages are never deleted automatically to make room.
- `SP-READ-1`: Marking read/unread (`PATCH`, `POST /read`, `POST /read-all`) is idempotent; unknown IDs succeed with no change.
- `SP-TITLE-1`: A saved page's `title` can be changed with `PUT /api/saved-pages/:id/title`. A blank title fails `400 InvalidTitle`; an unknown ID succeeds with no change.
- `SP-REMOVE-1`: Deleting immediately removes the page’s ID from the active `稍后阅读` list. The client ignores late window responses for that ID. Re-adding the same URL later creates a fresh unread page at the top.
- `SP-BOOKMARK-1`: **Bookmark export** (`GET /api/saved-pages/bookmarks`) downloads `saved-pages.html`, a Netscape bookmark file listing every saved page oldest first as `<DT><A HREF ADD_DATE TOREAD>title</A>`. `ADD_DATE` is the save time in Unix seconds and `TOREAD` is `1` for unread, `0` for read. URL credentials are stripped from links and titles (`CM-URL-5`), and text is HTML-escaped. Article content is not included.
- `SP-BOOKMARK-2`: **Bookmark import** runs in the browser, which reads the file and adds its links one at a time through `POST /api/saved-pages`, so `SP-ADD-*` and `SP-LIMIT-1` apply unchanged and a page is never stored without content. It takes every `http`/`https` link, drops exact repeats of an address, ignores folders, and goes from the oldest `ADD_DATE` to the newest (links without one first, ties in file order), so the newest ends on top. A link with `TOREAD="0"` is marked read after it is added; all others stay unread.
- `SP-BOOKMARK-3`: During an import, an already saved link counts as skipped. A link that is invalid or whose page cannot be fetched or extracted (including a timeout or `429`) counts as failed, and the import continues. Any other error (page cap, network, server, or marking an added link read) stops it and shows that error; the added page still counts as imported, and links not reached are neither saved nor counted. One import runs at a time. It continues while moving around the app, ends when the page closes or the session ends, and importing the same file again skips the links already saved.

## Interface

- **Add dialog (`新增文章链接`)**: triggered from `稍后阅读` row/list menu or empty state; requires `http`/`https` URL. Shows `添加中…` while fetching; on success closes, shows `文章已添加`, and stays on the current page (the new unread page is prepended when `稍后阅读` is the active list); on duplicate closes with `该文章已在稍后阅读中`.
- **Feed item reader header**: `保存到稍后阅读` button saves the open item without navigating away (`已保存到稍后阅读`).
- **Bookmark import/export**: `导入…` and `导出…` follow `新增文章链接` in the `稍后阅读` row and list menus; **Settings → 文章与订阅** has the same actions plus progress, stop, and failed links ([settings.md](settings.md)). Starting an import from a menu shows toast `正在导入书签，可在设置中查看进度和失败的链接`. While any import runs, the menu item is disabled and reads `正在导入 {current}/{total}`.
- **Rename**: `重命名` in the saved-page reader overflow menu opens dialog `重命名文章`, prefilled with the current title.
- **Delete**: `删除` in the saved-page reader overflow menu asks `window.confirm` before deleting and returning to `/later`.

## API

| Method | Path | Request | Success | Errors |
| --- | --- | --- | --- | --- |
| GET | `/api/saved-pages/order` | `unread?`, `keep?` | `200 { boundary, ids }` | `RequestFailed` 400, `SavedPageRepositoryError` 500 |
| GET | `/api/saved-pages` | `ids` (required, comma-separated) | `200 { items }` | `RequestFailed` 400, `SavedPageRepositoryError` 500 |
| GET | `/api/saved-pages/unread-count` | — | `200 { count, boundary }` | `SavedPageRepositoryError` 500 |
| GET | `/api/saved-pages/:id` | `id` | `200 { item \| null }` | `SavedPageRepositoryError` 500 |
| GET | `/api/saved-pages/bookmarks` | — | `200` `text/html` attachment `saved-pages.html` | `SavedPageRepositoryError` 500 |
| POST | `/api/saved-pages` | `{ url }` | `201 { item }` | `InvalidPageUrl` 400, `SavedPageLimitExceeded` 400, `SavedPageAlreadyExists` 409 `{ id, url }`, `CM-FETCH` 422, `TooManyRequests` 429, 500 |
| POST | `/api/feed-items/:id/save` | `id` | `201 { item }` | `FeedItemNotFound` 404, `FeedItemUrlMissing` 400, `SavedPageLimitExceeded` 400, `SavedPageAlreadyExists` 409 `{ id, url }`, `CM-FETCH` 422, `TooManyRequests` 429, 500 |
| PATCH | `/api/saved-pages/:id` | `{ read }` | `204` | `SavedPageRepositoryError` 500 |
| POST | `/api/saved-pages/read` | `{ ids }` | `204` | `SavedPageRepositoryError` 500 |
| POST | `/api/saved-pages/read-all` | `{ before }` | `204` | `RequestFailed` 400, `SavedPageRepositoryError` 500 |
| PUT | `/api/saved-pages/:id/title` | `{ title }` | `204` | `InvalidTitle` 400, `SavedPageRepositoryError` 500 |
| DELETE | `/api/saved-pages/:id` | `id` | `204` | `SavedPageRepositoryError` 500 |

`SavedPage`: `{ id, url, title, description?, content, publishedAt?, read }`.

## Messages

| Code / Situation | Text |
| --- | --- |
| `InvalidPageUrl` | 请输入有效的 http 或 https 链接 |
| `SavedPageAlreadyExists` | 该文章已在稍后阅读中 |
| `SavedPageLimitExceeded` | 稍后阅读最多保存 10000 篇 |
| `SavedPageRepositoryError` | 暂时无法访问稍后阅读，请稍后重试 |
| added / saved toast | 文章已添加 / 已保存到稍后阅读 |
| empty state | 留一篇，慢慢读 / 保存感兴趣的文章链接，在这里专注阅读。 / 新增文章链接 |
| `InvalidTitle` / renamed | 请输入标题 / 标题已修改 |
| delete confirm | 删除这篇稍后阅读？删除后无法恢复。 |

## Acceptance

```gherkin
Feature: Saved pages
  Scenario: Adding a link via the dialog stays on the current page
    When I add "https://example.com/post" via the dialog
    Then toast "文章已添加" appears, the page stays unread, and the URL does not change

  Scenario: Adding an already-saved URL via the dialog reports the duplicate
    Given "https://example.com/post" is already saved
    When I submit "https://example.com/post?utm_source=x"
    Then no duplicate is created, toast "该文章已在稍后阅读中" appears, and the URL does not change

  Scenario: Saving a feed item that has feed content does not fetch the webpage
    Given a feed item has feed content
    When I click "保存到稍后阅读"
    Then the saved page uses the item's content without an external fetch

  Scenario: Importing bookmarks adds new links and reports the rest
    Given "https://example.com/a" is already saved
    When I import a bookmark file with that link, a readable page, and a page that answers 404
    Then the result reads "已导入 1 篇，跳过 1 篇，失败 1 篇" and lists the failed link
    And only the readable page is added
```
