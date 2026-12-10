import { createEffect, onSettled } from 'solid-js';

export function useSubscribeFieldFocus(props: {
  error?: string;
  busy: boolean;
}): (element: HTMLElement) => void {
  let field: HTMLElement | undefined;
  const scheduleFocus = () => queueMicrotask(() => field?.focus());

  onSettled(scheduleFocus);

  createEffect(
    () => ({ error: props.error, busy: props.busy }),
    ({ error, busy }) => {
      if (error && !busy) scheduleFocus();
    }
  );

  return (element) => {
    field = element;
  };
}
