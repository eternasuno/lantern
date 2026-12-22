# Background Refresh, Parsing & Retention

Feed fetching, parsing (`FD-PARSE`), item selection/retention (`FD-SEL`), sync (`FD-SYNC`), and the background scheduler (`FD-SCHED`). Normal feeds refresh silently in the background; only feeds with repeated failures surface an indicator for manual handling.

## Rules

### FD-FETCH & FD-PARSE — Fetching and Parsing
- `FD-FETCH-1`: Fetches feed URLs with SSRF IP filtering (`CM-FETCH-2`), redirect re-validation, `15s` timeout, and `10 MiB` max body. Non-2xx fails `FetchFeedError` (except the `304` of `FD-FETCH-2`); invalid feed fails `FeedParserError`. Entry URLs resolve against the final response URL.
- `FD-FETCH-2`: Each successful import stores the response's `ETag` and `Last-Modified` with the feed's schedule, replacing the previous values; a missing or over 1024-byte value, one with control characters, or a bare `*` is stored as absent. Background and manual refreshes send the stored values as `If-None-Match` and `If-Modified-Since`. A `304` answer to such a request is a successful refresh that skips parsing and changes no items, feed metadata, or stored validators. A failed fetch or parse keeps the stored validators. Changing the retention setting clears them for every feed, so the next refresh downloads the full feed and can import entries the old limit left out or the change pruned. Two consequences are accepted: validators are also sent to redirect targets, so a feed that moves can answer `304` until its new source changes, and an item marked unread takes source updates (`FD-SYNC-2`) only from the next changed response. Previews never send validators.
- `FD-PARSE-1`: Supports RSS, Atom, RDF, and JSON Feed (stripping leading UTF-8 BOM), bounded to at most 1000 items, XML nesting depth `<= 64`, and a `40 MiB` cumulative sanitized output budget. Each relative link copies the `xml:base` in scope, so the XML size times the total length of nested `xml:base` values may not exceed 1 GiB (about 100 bytes of base in a 10 MiB feed). Failure is total.
- `FD-PARSE-2`: Entry URL takes RSS/RDF `link`, JSON Feed `url` (ignoring `external_url`), or Atom `rel="alternate"` (preferring `text/html`, then untyped, then any alternate). When that link is missing or invalid, the entry's GUID (`FD-PARSE-7`) is the URL if it is an absolute `http`/`https` URL, except an RSS/RDF `guid` with `isPermaLink="false"`. Otherwise the entry has no URL (`FD-PARSE-8`).
- `FD-PARSE-3`: Plain text summaries/contents in Atom (`text`, `text/plain`, untyped) and JSON Feed (`summary`, `content_text`) are HTML-escaped before sanitization. RSS/RDF use `content:encoded` for content (never `description` as content); Atom ignores `content[src]`; JSON Feed prefers non-blank `content_html` over `content_text`.
- `FD-PARSE-4`: Publish time uses RSS `pubDate`, Atom `published` (ignoring `updated`), RDF `dc:date`, or JSON Feed `date_published` (ignoring `date_modified`). Unparseable or missing dates remain absent.
- `FD-PARSE-5`: Feed title falls back to `baseUrl` host when empty. Only the subscription preview uses it (`FD-TITLE-1`).
- `FD-PARSE-6`: Feed icon is RSS/RDF `<image><url>`, Atom `icon` then `logo`, or JSON Feed `favicon` then `icon`; relative values resolve against `baseUrl`, only credential-free `http`/`https` URLs up to 2048 bytes are kept, otherwise the icon is absent. Each successful refresh replaces the stored `iconUrl`. Feed site URL (`siteUrl`) is the RSS/RDF channel `<link>`, the Atom feed-level `rel="alternate"` link, or JSON Feed `home_page_url`, with the same normalization (resolved against `baseUrl`, credential-free `http`/`https`, up to 2048 bytes, otherwise absent), and each successful refresh replaces the stored `siteUrl` too.
- `FD-PARSE-7`: Entry GUID is RSS/RDF `guid` (an RSS 1.0 item without one uses its `rdf:about`), Atom `id`, or JSON Feed `id` (a string, or a number kept as its JSON text; other JSON types leave it absent). It is trimmed of surrounding whitespace; a blank value or one over 2048 bytes leaves the GUID absent. GUIDs compare as exact strings.
- `FD-PARSE-8`: An entry without a URL is kept without one. If it also has no GUID, its GUID is the fingerprint: the lowercase hex SHA-256 of its normalized title, a NUL byte, and its normalized `content` (else `description`, else empty). An entry without URL or GUID whose title, description, and content are all blank is dropped silently. HTML of an entry without a URL resolves relative links against the final response URL with credentials removed.

### FD-SEL & FD-SYNC — Selection, Retention & Sync
- `FD-SEL-1`: Let `N` be the current retention setting read inside the success transaction (`FD-SYNC-1`, `SET-VAL-1`, default `100`). Take the first `N` distinct entries from the source in source order (collapsing entries with the same identity, `FD-ID-1`, to the first occurrence).
- `FD-SEL-2`: In source order, an entry with a GUID matches the stored item with that GUID; otherwise (no GUID, or no stored item with it) an entry with a URL matches a not-yet-matched stored item without a GUID that has the same URL, and a GUID entry matched this way gives that item its GUID. Each stored item matches at most one entry. Unmatched entries are imported; matched items keep their id and read state and take source updates per `FD-SYNC-2`.
- `FD-SEL-3`: Retained items = stored items present in the top `N` source entries + remaining stored items (newest first) up to `N` total, ignoring read state. All other stored items of that feed are deleted.
- `FD-SEL-4`: New items in a sync are assigned monotonically increasing IDs from last listed to first so the source's newest/first entry gets the largest ID and sorts on top.
- `FD-SYNC-1`: Imported source fields (`url`, `title`, `description`, `content`, `publishedAt`) of stored items change only per `FD-SYNC-2` (`read` and `extractedContent` remain mutable). Failed HTML sanitization skips only that bad entry and logs it. Fetch and parse run outside the write transaction. On success, the transaction verifies that the attempt is still running, reads current retention and the feed's stored item references in descending ID order, and plans and applies the insertions, source updates, and deletions (`FD-SEL`, `FD-SYNC-2`). A refresh committing after a retention decrease uses the new limit. Feed `siteUrl` and `iconUrl` are updated (`title` never is, `FD-TITLE-1`) and the claimed attempt is marked `succeeded` in the same transaction, which sets `updatedAt` to its finish time, resets `failureCount` to `0`, clears `lastError`, and schedules the next refresh (`FD-SCHED-3`).
- `FD-SYNC-2`: Every sync gives each matched item (`FD-SEL-2`) its entry's `url`, including no URL, clearing `extractedContent` when the URL changes. Unread matched items also take the entry's `title`, `description`, `content`, and `publishedAt`; read items keep those four fields, so a read article's text never changes under the reader. Source updates never change `read`.

### FD-SCHED — Refresh Queue & Scheduler
- `FD-SCHED-1`: Every feed has a stored next refresh time. A feed is created due immediately (subscription, OPML import), so it refreshes at once. A successful attempt sets the next refresh to `30 minutes` after it finished; a failed one follows `FD-SCHED-4`. Startup refreshes only overdue feeds (including feeds whose attempt was interrupted, `FD-SCHED-3`), not every feed. `POST /api/feeds/:id/refresh` marks the feed due and answers `202`, also for an unknown id; if that feed is already refreshing, the request coalesces into the running attempt, which schedules the next refresh when it finishes. A manual refresh ignores any backoff or `Retry-After` wait.
- `FD-SCHED-2`: The database is the queue: a worker claims the oldest due feed that has no `running` attempt by recording a `running` attempt in one write transaction, so at most one refresh runs per feed at a time and no in-memory dedupe state exists. Refreshes across feeds run through a bounded worker pool (default concurrency `5`). Idle workers wake on a subscription, OPML import, or manual refresh, and otherwise look for due feeds every minute.
- `FD-SCHED-3`: Each refresh attempt starts `running` in `feed_refresh` and finishes `succeeded` or `failed` with its finish time. Fetch and parse failures carry a sanitized summary. A feed's `updatedAt` (finish time of its last success), `failureCount` (consecutive failures since then), and `lastError` (the last failure's summary, cleared by a success) are stored with its schedule and updated in the transaction that finishes the attempt. Finishing an attempt prunes that feed’s history to its newest `10` finished attempts. Once `failureCount >= 3`, the UI shows a warning indicator on that feed so the user can inspect the error, manually trigger a retry (`POST /api/feeds/:id/refresh`), or unsubscribe. Below 3 consecutive failures, failures remain silent in the UI. A database error claiming or finishing an attempt while the worker is live is logged and triggers immediate non-zero process exit. On startup, recovery prunes each feed with a `running` attempt to its newest `10` attempts and then marks remaining `running` attempts `failed` with error `interrupted`. Recovery preserves the stored refresh schedule and aggregates.
- `FD-SCHED-4`: After a failed fetch or parse, the next refresh waits `30 minutes`, `1 hour`, `2 hours`, then `4 hours` for the first, second, third, and every later consecutive failure. When a `429` or `503` response carries a valid `Retry-After` (seconds or HTTP date), the next refresh is the later of that time, capped at `24 hours` from the response, and the backoff time. A success returns the feed to the `30 minutes` interval.

## Acceptance

```gherkin
Feature: Selection and retention (N = 3)
  Scenario Outline: Pure selection preserves existing positions and prunes oldest unlisted items
    Given stored items (top to bottom) are "<stored>"
    And source lists (top to bottom) "<source>"
    When selection runs with N = 3
    Then resulting stored items (top to bottom) are "<after>"

    Examples:
      | stored | source  | after |
      |        | d c b a | d c b |
      | d c b  | e d c b | e d c |
      | e d c  | f       | f e d |
      | e d c  | c e d   | e d c |
      | e d c  | e x d c | x e d |

Feature: Conditional requests and failure backoff
  Scenario: An unchanged feed is not downloaded again
    Given a feed whose last import stored the ETag "v1"
    When it refreshes and the server answers 304 to `If-None-Match: "v1"`
    Then its items are unchanged, `updatedAt` is the finish time, and `failureCount` is 0
    And the next refresh is due 30 minutes later

  Scenario: Retry-After outlasts the backoff
    Given a feed with no recorded failures
    When its server answers 429 with `Retry-After: 7200`
    Then the next refresh is due 2 hours later
    And a manual refresh still fetches it at once

Feature: Item identity and source updates
  Scenario: A changed link with the same GUID updates the stored item
    Given a stored item with GUID "g1" and URL "https://a.example/old"
    When the source lists GUID "g1" with URL "https://a.example/new"
    Then the item keeps its id and read state and its URL becomes "https://a.example/new"
    And its cached extracted content is cleared

  Scenario: An entry without link or GUID is identified by its fingerprint
    Given the source lists an entry with title "T", content "C", and neither link nor GUID
    When the feed refreshes twice
    Then one item without a URL is stored, its GUID the SHA-256 fingerprint of "T" and "C"

  Scenario: A fingerprinted entry that later gains a link or GUID becomes a new item
    Given a stored item identified by the fingerprint of "T" and "C"
    When the source lists the same entry with a link or a GUID
    Then the entry is imported as a new unread item
    And the fingerprinted item stays until retention prunes it (FD-SEL-3)

  Scenario: Entries sharing a link but with distinct GUIDs stay separate
    When the source lists GUIDs "g1" and "g2", both linking to "https://a.example/"
    Then two items are stored

  Scenario: A read item keeps its content while an unread item takes the new content
    Given stored items "r" (read) and "u" (unread) whose source content later changes
    When the feed refreshes
    Then "r" keeps its stored title and content
    And "u" shows the new title and content and stays unread
```
