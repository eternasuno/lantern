import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import type { Folder } from '../api';
import { t } from '../i18n';
import { Dialog } from '../ui';
import { SubscribePreviewForm } from './SubscribePreviewForm';
import { SubscribeUrlForm } from './SubscribeUrlForm';
import {
  previewFeedUrl,
  type SubscribeOutcomeHandlers,
  subscribeToPreviewed,
} from './subscribeActions';
import { createSubscribeState } from './subscribeState';

interface SubscribeFeedDialogProps extends SubscribeOutcomeHandlers {
  open: boolean;
  folders: ReadonlyArray<Folder>;
}

/**
 * `FD-PREVIEW-1` / `FD-SUB-1`: two-step subscribe dialog. A duplicate
 * subscription (`409 FeedAlreadyExists`) closes the dialog, shows the info
 * toast, and opens the already subscribed feed.
 */
export function SubscribeFeedDialog(
  props: SubscribeFeedDialogProps
): JSX.Element {
  const state = createSubscribeState(props);

  return (
    <Dialog
      open={props.open}
      title={t('feeds.subscribeTitle')}
      closeLabel={t('common.close')}
      busy={state.busy()}
      onClose={props.onClose}
    >
      <Show
        when={state.preview()}
        fallback={
          <SubscribeUrlForm
            url={state.url()}
            error={state.error()}
            busy={state.busy()}
            onUrl={state.setUrl}
            onSubmit={() => void previewFeedUrl(state)}
            onCancel={props.onClose}
          />
        }
      >
        {(current) => (
          <SubscribePreviewForm
            preview={current()}
            folders={props.folders}
            folderId={state.folderId()}
            error={state.error()}
            busy={state.busy()}
            onFolder={state.setFolderId}
            onBack={() => {
              state.setPreview(null);
              state.setError(undefined);
            }}
            onSubmit={() => void subscribeToPreviewed(props, state, current())}
          />
        )}
      </Show>
    </Dialog>
  );
}
