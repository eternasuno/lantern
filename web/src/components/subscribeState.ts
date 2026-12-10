import { createSignal } from 'solid-js';
import type { FeedPreview } from '../api';
import { createOpenReset } from './createOpenReset';

export type SubscribeState = ReturnType<typeof createSubscribeState>;

interface SubscribeStateProps {
  open: boolean;
}

/** Signals for the two-step subscribe dialog, reset on every open. */
export const createSubscribeState = (props: SubscribeStateProps) => {
  const [url, setUrl] = createSignal('');
  const [preview, setPreview] = createSignal<FeedPreview | null>(null);
  const [folderId, setFolderId] = createSignal('');
  const [previewing, setPreviewing] = createSignal(false);
  const [submitting, setSubmitting] = createSignal(false);
  const [error, setError] = createSignal<string | undefined>(undefined);
  const busy = () => previewing() || submitting();

  createOpenReset(
    () => props.open,
    () => {
      setUrl('');
      setPreview(null);
      setFolderId('');
      setPreviewing(false);
      setSubmitting(false);
      setError(undefined);
    }
  );

  return {
    url,
    preview,
    folderId,
    previewing,
    submitting,
    error,
    busy,
    setUrl,
    setPreview,
    setFolderId,
    setPreviewing,
    setSubmitting,
    setError,
  };
};
