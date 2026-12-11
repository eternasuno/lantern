# External API & API Tokens

A token-authenticated JSON API under `/external/api/*` for scripts, iOS Shortcuts, and browser extensions. Today it offers one endpoint: adding a link to `稍后阅读`. Tokens are managed in `/settings` → `API`.

## Rules

- `EX-AUTH-1`: Every `/external/api/*` request must carry `Authorization: Bearer <token>` (scheme case-insensitive, one space, then the token). A missing, malformed, unknown, or revoked token answers `401 Unauthorized`. The session cookie is never accepted, and no `Origin`/`Referer` check applies: browsers never attach the header on their own, so cross-site requests cannot forge it.
- `EX-AUTH-2`: Token checks are not rate-limited: per-IP limits would block legitimate clients sharing an address, and a 256-bit random secret cannot be guessed.
- `EX-AUTH-3`: Unknown paths under `/external/api/*` (after authentication) answer `404 { "error": "RequestFailed" }`, never the SPA page. Responses carry `Cache-Control: no-store`. Request bodies are limited to `4 KiB`.
- `EX-SAVE-1`: `POST /external/api/saved-pages` behaves exactly like `POST /api/saved-pages`: the same URL validation, duplicate check before fetching, extraction, cap, and response (`SP-ADD-*`, `SP-LIMIT-1`, `CM-FETCH-*`).
- `EX-TOKEN-1`: A token has a name (trimmed, `1..64` characters, duplicates allowed) and a creation time. At most `20` tokens exist; creating another fails `400 APITokenLimitExceeded`; an invalid name fails `400 InvalidAPITokenName`.
- `EX-TOKEN-2`: The server generates the secret (`lt_` + 43 base64url characters from 32 random bytes) and stores only its SHA-256 hash. The plaintext is returned once in the create response and never again: not in the token list, logs, or errors.
- `EX-TOKEN-3`: Revoking deletes the token and takes effect on the next request. Revoking an unknown ID succeeds with no change.

## Interface

`/settings` section **`API`** (fourth, after `外部服务`, icon `key`):

- Group `API Token` with count `N / 20` in the heading, hint `外部应用凭 Token 调用 Lantern 的 API，例如把链接添加到稍后阅读。`, rows of name + `创建于 <date>` (localized short date) with a `撤销` button (accessible name `撤销 Token「<name>」`; confirms `撤销 Token「<name>」？使用它的应用将无法再调用 API。`, toast `Token 已撤销`), empty state `还没有 Token`, and footer button `生成 Token` (disabled at 20 tokens with hint `最多 20 个 Token，请先撤销不再使用的 Token。`).
- `生成 Token` opens dialog `生成 Token` with a required `名称` input (placeholder `例如：iPhone 快捷指令`) and submit `生成` (`生成中…`). On success the same dialog switches to `Token 已生成`: a read-only `Token` field holding the secret, the warning `请立即复制并妥善保存，关闭后将无法再次查看。`, a `复制` button (toast `已复制`, or `复制失败，请手动选择复制` when the clipboard is unavailable), and `完成`. Closing the dialog in any way discards the secret from memory. Failures show as an error toast and keep the dialog open.
- Group `用法示例` with hint `用 Token 把链接添加到稍后阅读：` and a read-only code block: `curl -X POST <origin>/external/api/saved-pages -H 'Authorization: Bearer <Token>' -H 'Content-Type: application/json' -d '{"url":"https://example.com/post"}'`, where `<origin>` is the page origin.
- The token list loads each time the section is entered. The section has no unsaved draft, so it never triggers the unsaved-changes prompts.

## API

| Method | Path | Auth | Request | Success | Errors |
| --- | --- | --- | --- | --- | --- |
| POST | `/external/api/saved-pages` | Bearer token | `{ url }` | `201 { item }` (`SavedPage`) | `Unauthorized` 401, plus every `POST /api/saved-pages` error |
| GET | `/api/settings/tokens` | session | — | `200 { items: [{ id, name, createdAt }] }` (creation order) | `APITokenRepositoryError` 500 |
| POST | `/api/settings/tokens` | session + CSRF | `{ name }` | `201 { item: { id, name, createdAt }, token }` | `RequestFailed` 400, `InvalidAPITokenName` 400, `APITokenLimitExceeded` 400, `APITokenRepositoryError` 500 |
| DELETE | `/api/settings/tokens/:id` | session + CSRF | — | `204` | `APITokenRepositoryError` 500 |

## Messages

| Code / Situation | Text |
| --- | --- |
| `InvalidAPITokenName` | 请输入 1–64 个字符的名称 |
| `APITokenLimitExceeded` | 最多只能创建 20 个 Token |
| `APITokenRepositoryError` | 暂时无法访问 API Token，请稍后重试 |
| section / group | API / API Token |
| toasts | Token 已撤销 / 已复制 / 复制失败，请手动选择复制 |

## Acceptance

```gherkin
Feature: External API
  Scenario: A generated token saves a link to Read Later
    Given I generate a token named "脚本" in "/settings" → "API"
    When POST /external/api/saved-pages is sent with that token and {"url": "<article>"} and no Origin header
    Then it answers 201 and the article appears unread in "稍后阅读"

  Scenario: A revoked token is rejected
    Given I revoke the token "脚本"
    When POST /external/api/saved-pages is sent with it
    Then it answers 401 Unauthorized

  Scenario: The secret is shown once
    When I close the "Token 已生成" dialog
    Then GET /api/settings/tokens lists the token without its secret
```
