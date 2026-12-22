import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import { formatRelativeTime, locale, t } from '../i18n';
import {
  articleSource,
  buildLibraryUrl,
  htmlToPlainText,
  type LibraryArticle,
  type LibraryScope,
  toggleArticleRead,
} from '../state';
import { now } from '../state/clock';
import { isListTransitionUpdating } from '../ui';
import { isGroupedScope } from './articleListScope';
import { openInNewTab } from './openInNewTab';
import { SiteIcon } from './SiteIcon';

interface ArticleRowProps {
  row: LibraryArticle;
  scope: LibraryScope;
  unreadOnly: boolean;
  active: boolean;
  onNavigate: (url: string) => void;
}

const isPlainPrimaryClick = (event: MouseEvent): boolean =>
  event.button === 0 &&
  !event.metaKey &&
  !event.ctrlKey &&
  !event.shiftKey &&
  !event.altKey;

/**
 * `LIB-ROW-1`: card row with a leading read toggle, title (3 lines), summary
 * (3 lines), then source + relative time. Plain
 * left-click opens the reader; modified and middle clicks open the original URL when present.
 */
export function ArticleRow(props: ArticleRowProps): JSX.Element {
  const href = (): string =>
    buildLibraryUrl(props.scope, {
      articleId: props.row.id,
      unreadOnly: props.unreadOnly,
    });
  const html = (): string | undefined =>
    props.row.description ?? props.row.content;

  const onClick = (event: MouseEvent): void => {
    event.preventDefault();
    if (!isPlainPrimaryClick(event)) {
      openInNewTab(props.row.url);

      return;
    }

    props.onNavigate(href());
  };

  return (
    <div
      class={[
        'group/row px-2 py-0.5',
        // Rows mounted by a list transition enter through the transition instead.
        isListTransitionUpdating() ? '' : 'animate-fade-in',
      ]}
      data-read={props.row.read ? '' : undefined}
    >
      <div
        class={[
          'group relative flex items-start gap-1 rounded-box border py-2.5 pr-3 pl-1 transition-colors',
          props.active
            ? 'border-primary/80 bg-base-100'
            : 'border-transparent hover:bg-base-content/5',
        ]}
      >
        <ReadToggle row={props.row} />
        <a
          href={href()}
          class="flex min-w-0 flex-1 flex-col gap-1 rounded-field focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-primary"
          aria-current={props.active ? 'true' : undefined}
          onClick={onClick}
          onAuxClick={(event) => {
            if (event.button === 1) {
              event.preventDefault();
              openInNewTab(props.row.url);
            }
          }}
        >
          <span class="line-clamp-3 text-[0.9375rem] leading-snug font-semibold group-data-[read]/row:opacity-70">
            {props.row.title}
          </span>
          <RowSummary html={html()} />
          <RowSourceMeta row={props.row} scope={props.scope} />
        </a>
      </div>
    </div>
  );
}

function RowSummary(props: { html: string | undefined }): JSX.Element {
  const text = (): string => htmlToPlainText(props.html);

  return (
    <Show when={text()}>
      {(summary) => (
        <span class="line-clamp-3 text-xs leading-relaxed opacity-70">
          {summary()}
        </span>
      )}
    </Show>
  );
}

function hasSourceMeta(scope: LibraryScope, row: LibraryArticle): boolean {
  return !isGroupedScope(scope) || Boolean(row.publishedAt);
}

function RowSourceMeta(props: {
  row: LibraryArticle;
  scope: LibraryScope;
}): JSX.Element {
  const grouped = (): boolean => isGroupedScope(props.scope);
  return (
    <Show when={hasSourceMeta(props.scope, props.row)}>
      <span class="mt-0.5 flex min-w-0 items-center gap-1.5 text-xs opacity-70">
        <Show when={!grouped()}>
          <Show when={props.scope.kind !== 'feed'}>
            <SiteIcon
              srcs={articleSource(props.row).iconSrcs}
              fallback="rss"
              size={14}
            />
          </Show>
          <span class="min-w-0 truncate">{articleSource(props.row).title}</span>
        </Show>
        <Show when={props.row.publishedAt}>
          {(publishedAt) => (
            <>
              <Show when={!grouped()}>
                <span aria-hidden="true">·</span>
              </Show>
              <time class="shrink-0 tabular-nums" datetime={publishedAt()}>
                {formatRelativeTime(publishedAt(), locale(), now())}
              </time>
            </>
          )}
        </Show>
      </span>
    </Show>
  );
}

/**
 * Unread rows show a solid dot; read rows show a hollow circle only while the row
 * is hovered or the button has keyboard focus.
 */
function ReadToggle(props: { row: LibraryArticle }): JSX.Element {
  const label = (): string => t('library.readToggle');

  return (
    <button
      type="button"
      class="group/toggle flex size-5 shrink-0 items-center justify-center rounded-full transition-colors hover:bg-base-content/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary pointer-coarse:-mt-1.5 pointer-coarse:size-8"
      aria-pressed={props.row.read ? 'true' : 'false'}
      aria-label={label()}
      title={label()}
      onClick={(event) => {
        event.preventDefault();
        event.stopPropagation();
        void toggleArticleRead(props.row, !props.row.read);
      }}
    >
      <span
        class="size-2 rounded-full border border-current bg-current text-primary shadow-(--lamp-glow) group-data-[read]/row:shadow-none group-data-[read]/row:bg-transparent group-data-[read]/row:text-base-content group-data-[read]/row:opacity-0 group-data-[read]/row:group-hover:opacity-50 group-data-[read]/row:group-focus-visible/toggle:opacity-50 group-data-[read]/row:pointer-coarse:opacity-50"
        aria-hidden="true"
      />
    </button>
  );
}
