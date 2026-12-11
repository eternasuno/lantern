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

export const createApiToken = (name: string): Promise<string | undefined> =>
  runSave('apiTokenCreate', async () => {
    const session = sessionGeneration();
    try {
      const { item, token } = await settingsApi.createToken(name.trim());
      if (sessionGeneration() !== session) return undefined;

      listGeneration += 1;
      setApiTokens((tokens) => [...(tokens ?? []), item]);

      return token;
    } catch (error) {
      if (sessionGeneration() === session) toastSettingsError(error);

      return undefined;
    }
  });

export const revokeApiToken = (id: string): Promise<void> =>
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
