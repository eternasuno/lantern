import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, For, Show } from 'solid-js';
import type { ApiToken } from '../api';
import { locale, t } from '../i18n';
import { apiTokens, isSaving, revokeApiToken } from '../state';
import { Button, SettingsGroup, SettingsRow } from '../ui';
import { ApiTokenDialog } from './ApiTokenDialog';

const TOKEN_LIMIT = 20;

const formatCreatedAt = (iso: string): string => {
  const timestamp = Date.parse(iso);
  if (Number.isNaN(timestamp)) return '';

  return new Intl.DateTimeFormat(locale(), { dateStyle: 'short' }).format(
    timestamp
  );
};

function TokenRow(props: { token: ApiToken }): JSX.Element {
  const revoke = () => {
    if (
      window.confirm(t('apiTokens.revokeConfirm', { name: props.token.name }))
    ) {
      void revokeApiToken(props.token.id);
    }
  };

  return (
    <div class="flex items-center justify-between gap-3 px-4 py-3.5">
      <div class="min-w-0">
        <p class="wrap-anywhere text-sm font-medium">{props.token.name}</p>
        <p class="text-xs text-base-content/60">
          {t('apiTokens.createdAt', {
            date: formatCreatedAt(props.token.createdAt),
          })}
        </p>
      </div>
      <Button
        variant="ghost"
        size="sm"
        class="shrink-0 text-error"
        disabled={isSaving()}
        aria-label={t('apiTokens.revokeLabel', { name: props.token.name })}
        onClick={revoke}
      >
        {t('apiTokens.revoke')}
      </Button>
    </div>
  );
}

function TokenRows(): JSX.Element {
  return (
    <Show when={apiTokens()}>
      {(tokens) => (
        <For
          each={tokens()}
          fallback={<SettingsRow description={t('apiTokens.empty')} />}
        >
          {(token) => <TokenRow token={token} />}
        </For>
      )}
    </Show>
  );
}

function TokenFooter(props: {
  onOpen: (opener: HTMLButtonElement) => void;
}): JSX.Element {
  const hintId = createUniqueId();
  const atLimit = () => (apiTokens()?.length ?? 0) >= TOKEN_LIMIT;

  return (
    <>
      <Show when={atLimit()}>
        <p id={hintId} class="mr-auto text-xs text-base-content/60">
          {t('apiTokens.limitHint')}
        </p>
      </Show>
      <Button
        variant="primary"
        size="sm"
        disabled={apiTokens() === undefined || atLimit() || isSaving()}
        aria-describedby={atLimit() ? hintId : undefined}
        onClick={(event) => props.onOpen(event.currentTarget)}
      >
        {t('apiTokens.create')}
      </Button>
    </>
  );
}

function ApiUsage(): JSX.Element {
  const example = `curl -X POST ${window.location.origin}/external/api/saved-pages -H 'Authorization: Bearer <Token>' -H 'Content-Type: application/json' -d '{"url":"https://example.com/post"}'`;

  return (
    <SettingsGroup title={t('apiTokens.usageHeading')}>
      <SettingsRow stacked description={t('apiTokens.usageHint')}>
        <pre class="overflow-x-auto rounded-field bg-base-300 p-3 font-mono text-xs">
          <code>{example}</code>
        </pre>
      </SettingsRow>
    </SettingsGroup>
  );
}

export function ApiTokensSection(): JSX.Element {
  const [opener, setOpener] = createSignal<HTMLButtonElement | undefined>(
    undefined,
    {
      name: 'apiTokenDialogOpener',
    }
  );

  return (
    <div class="flex flex-col gap-6">
      <SettingsGroup
        title={t('apiTokens.heading')}
        aside={
          <Show when={apiTokens()}>
            {(tokens) => (
              <span class="text-xs tabular-nums opacity-60">
                {t('apiTokens.count', { count: tokens().length })}
              </span>
            )}
          </Show>
        }
        footer={<TokenFooter onOpen={setOpener} />}
      >
        <SettingsRow description={t('apiTokens.hint')} />
        <TokenRows />
      </SettingsGroup>
      <ApiUsage />
      <Show when={opener()} keyed>
        {(button) => (
          <ApiTokenDialog
            opener={button}
            onClose={() => setOpener(undefined)}
          />
        )}
      </Show>
    </div>
  );
}
