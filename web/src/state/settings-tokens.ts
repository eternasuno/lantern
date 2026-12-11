import { createSignal, flush } from 'solid-js';
import { type ApiToken, settingsApi } from '../api';
import { onSessionCleared, sessionGeneration } from './session';
import {
  commitServiceCall,
  runSave,
  toastSettingsError,
} from './settings-store';

const [apiTokens, setApiTokens] = createSignal<
  ReadonlyArray<ApiToken> | undefined
>(undefined, { name: 'apiTokens' });

export { apiTokens };

let listGeneration = 0;

onSessionCleared(() => setApiTokens(undefined));

export const loadApiTokens = async (): Promise<void> => {
  const session = sessionGeneration();
  const generation = ++listGeneration;
  const isCurrent = () =>
    sessionGeneration() === session && listGeneration === generation;

  try {
    const tokens = await settingsApi.listTokens();
    if (isCurrent()) setApiTokens(tokens);
  } catch (error) {
    if (isCurrent()) toastSettingsError(error);
  } finally {
    flush();
  }
};

export const createApiToken = async (
  name: string
): Promise<string | undefined> => {
  let secret: string | undefined;
  await runSave('apiTokenCreate', async () => {
    const session = sessionGeneration();
    try {
      const { item, token } = await settingsApi.createToken(name.trim());
      if (sessionGeneration() !== session) return false;

      listGeneration += 1;
      setApiTokens((tokens) => [...(tokens ?? []), item]);
      secret = token;
      return true;
    } catch (error) {
      return sessionGeneration() === session
        ? toastSettingsError(error)
        : false;
    }
  });
  return secret;
};

export const revokeApiToken = (id: string): Promise<boolean> =>
  runSave('apiTokenRevoke', () =>
    commitServiceCall(
      () => settingsApi.deleteToken(id),
      () => {
        listGeneration += 1;
        setApiTokens((tokens) => tokens?.filter((token) => token.id !== id));
      },
      'apiTokens.revokedToast'
    )
  );
