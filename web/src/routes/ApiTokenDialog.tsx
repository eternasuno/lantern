import type { JSX } from '@solidjs/web';
import { createSignal, onCleanup, onSettled, Show } from 'solid-js';
import { t } from '../i18n';
import { createApiToken, isSaving, savingAction } from '../state';
import { Button, Dialog, Input, showToast } from '../ui';

function TokenNameForm(props: {
  busy: boolean;
  onCreate: (name: string) => void;
}): JSX.Element {
  return (
    <form
      class="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        const name = new FormData(event.currentTarget).get('name');
        if (typeof name === 'string') props.onCreate(name);
      }}
    >
      <Input
        type="text"
        name="name"
        label={t('apiTokens.nameLabel')}
        placeholder={t('apiTokens.namePlaceholder')}
        required
        disabled={props.busy}
      />
      <div class="flex justify-end">
        <Button type="submit" variant="primary" size="sm" loading={props.busy}>
          {t(props.busy ? 'apiTokens.creating' : 'apiTokens.submit')}
        </Button>
      </div>
    </form>
  );
}

const copyToken = async (token: string): Promise<void> => {
  try {
    await navigator.clipboard.writeText(token);
    showToast(t('apiTokens.copiedToast'), 'success');
  } catch {
    showToast(t('apiTokens.copyFailed'), 'error');
  }
};

function CreatedToken(props: {
  secret: string;
  onDone: () => void;
}): JSX.Element {
  let field: HTMLInputElement | undefined;
  onSettled(() => field?.focus());

  return (
    <div class="flex flex-col gap-4">
      <Input
        ref={(element) => {
          field = element;
        }}
        type="text"
        label={t('apiTokens.tokenLabel')}
        value={props.secret}
        readonly
        class="font-mono"
        hint={t('apiTokens.createdWarning')}
        onFocus={(event) => event.currentTarget.select()}
      />
      <div class="flex justify-end gap-2">
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void copyToken(props.secret)}
        >
          {t('apiTokens.copy')}
        </Button>
        <Button variant="primary" size="sm" onClick={props.onDone}>
          {t('apiTokens.done')}
        </Button>
      </div>
    </div>
  );
}

export function ApiTokenDialog(props: {
  opener: HTMLElement;
  onClose: () => void;
}): JSX.Element {
  const [secret, setSecret] = createSignal<string | undefined>(undefined, {
    name: 'apiTokenSecret',
  });
  const busy = () => savingAction() === 'apiTokenCreate';
  let active = true;
  onCleanup(() => {
    active = false;
  });

  const create = async (name: string): Promise<void> => {
    if (isSaving()) return;
    const token = await createApiToken(name);
    if (active && token !== undefined) setSecret(token);
  };
  const close = () => {
    setSecret(undefined);
    props.onClose();
  };

  return (
    <Dialog
      open={true}
      opener={props.opener}
      title={t(secret() ? 'apiTokens.createdTitle' : 'apiTokens.dialogTitle')}
      busy={busy()}
      onClose={close}
      closeLabel={t('common.close')}
    >
      <Show
        when={secret()}
        fallback={<TokenNameForm busy={busy()} onCreate={create} />}
      >
        {(token) => <CreatedToken secret={token()} onDone={close} />}
      </Show>
    </Dialog>
  );
}
