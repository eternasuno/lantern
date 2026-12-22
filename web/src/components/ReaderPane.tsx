import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import { buildLibraryUrl, type LibraryScope, openArticle } from '../state';
import { SHEET_CLASSES } from '../ui';
import { ReaderEmptyState } from './ReaderEmptyState';
import { ReaderView } from './ReaderView';
import type { RenameTarget } from './RenameDialog';
import { deleteOpenArticle } from './readerActions';
import type { ReaderNav } from './readerNav';

interface ReaderPaneProps {
  scope: LibraryScope;
  unreadOnly: boolean;
  onNavigate: (url: string) => void;
  onRequestRename: (target: RenameTarget, opener?: HTMLElement) => void;
}

/**
 * `reader.md`: header actions (`RD-READ-1`, `RD-EXTRACT-1`, `RD-NAV-1`),
 * metadata (`RD-CONTENT-1`), and the extracted / default / embedded body
 * (`RD-WEBPAGE-1`).
 */
export function ReaderPane(props: ReaderPaneProps): JSX.Element {
  const nav: ReaderNav = {
    listUrl: () =>
      buildLibraryUrl(props.scope, { unreadOnly: props.unreadOnly }),
    laterUrl: () =>
      buildLibraryUrl({ kind: 'later' }, { unreadOnly: props.unreadOnly }),
    articleUrl: (articleId) =>
      buildLibraryUrl(props.scope, { articleId, unreadOnly: props.unreadOnly }),
    onNavigate: (url) => props.onNavigate(url),
  };

  return (
    <main
      class={[SHEET_CLASSES, 'flex h-full min-h-0 flex-col overflow-hidden']}
    >
      <Show when={openArticle()} fallback={<ReaderEmptyState />}>
        {(current) => (
          <ReaderView
            article={current()}
            nav={nav}
            onRename={(opener) => {
              const { kind, id, title } = current();
              props.onRequestRename({ kind, id, title }, opener);
            }}
            onDelete={() => void deleteOpenArticle(nav, current())}
          />
        )}
      </Show>
    </main>
  );
}
