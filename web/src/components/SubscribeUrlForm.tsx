import type { JSX } from '@solidjs/web';
import { t } from '../i18n';
import { SingleFieldForm } from './SingleFieldForm';
import { useSubscribeFieldFocus } from './useSubscribeFieldFocus';

interface SubscribeUrlFormProps {
  url: string;
  error?: string;
  busy: boolean;
  onUrl: (value: string) => void;
  onSubmit: () => void;
  onCancel: () => void;
}

/** `FD-PREVIEW-1`: step one asks for the feed URL and previews it. */
export function SubscribeUrlForm(props: SubscribeUrlFormProps): JSX.Element {
  const fieldRef = useSubscribeFieldFocus(props);

  return (
    <SingleFieldForm
      inputRef={fieldRef}
      type="url"
      label={t('feeds.feedUrlLabel')}
      placeholder={t('feeds.feedUrlPlaceholder')}
      value={props.url}
      error={props.error}
      onInput={props.onUrl}
      busy={props.busy}
      submitLabel={t(props.busy ? 'feeds.previewing' : 'feeds.previewSubmit')}
      onSubmit={props.onSubmit}
      onCancel={props.onCancel}
    />
  );
}
