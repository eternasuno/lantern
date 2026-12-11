import type { JSX } from '@solidjs/web';
import { t } from '../i18n';
import { SingleFieldFormBody } from './SingleFieldFormBody';
import { useSubscribeFieldFocus } from './useSubscribeFieldFocus';

interface SubscribeUrlFormProps {
  url: string;
  error?: string;
  busy: boolean;
  previewing: boolean;
  onUrl: (value: string) => void;
  onSubmit: () => void;
  onCancel: () => void;
}

/** `FD-PREVIEW-1`: step one asks for the feed URL and previews it. */
export function SubscribeUrlForm(props: SubscribeUrlFormProps): JSX.Element {
  const fieldRef = useSubscribeFieldFocus(props);

  return (
    <form
      class="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        props.onSubmit();
      }}
    >
      <SingleFieldFormBody
        inputRef={fieldRef}
        type="url"
        label={t('feeds.feedUrlLabel')}
        placeholder={t('feeds.feedUrlPlaceholder')}
        value={props.url}
        error={props.error}
        onInput={props.onUrl}
        busy={props.busy}
        submitLabel={t(
          props.previewing ? 'feeds.previewing' : 'feeds.previewSubmit'
        )}
        submitLoading={props.previewing}
        onCancel={props.onCancel}
      />
    </form>
  );
}
