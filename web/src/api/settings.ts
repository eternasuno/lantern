import {
  decodeApiTokens,
  decodeCreatedApiToken,
  decodeKindleSends,
  decodeSettings,
  isKindleSendRecord,
} from './decoders';
import { item, request, requestNoContent } from './request';
import type {
  ApiToken,
  BrowserlessSettingsInput,
  KindleSendRecord,
  KindleSends,
  KindleSettings,
  Settings,
  SmtpSettingsInput,
} from './types';

const TOKENS_PATH = '/api/settings/tokens';

export const settingsApi = {
  listTokens: (): Promise<Array<ApiToken>> =>
    request(TOKENS_PATH, decodeApiTokens),
  createToken: (name: string): Promise<{ item: ApiToken; token: string }> =>
    request(TOKENS_PATH, decodeCreatedApiToken, {
      method: 'POST',
      body: { name },
    }),
  deleteToken: (id: string): Promise<void> =>
    requestNoContent(`${TOKENS_PATH}/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  get: (): Promise<Settings> => request('/api/settings', decodeSettings),
  updateRetention: (retention: number): Promise<void> =>
    requestNoContent('/api/settings/retention', {
      method: 'PUT',
      body: { retention },
    }),
  saveBrowserless: (input: BrowserlessSettingsInput): Promise<void> =>
    requestNoContent('/api/settings/services/browserless', {
      method: 'PUT',
      body: input,
    }),
  deleteBrowserless: (): Promise<void> =>
    requestNoContent('/api/settings/services/browserless', {
      method: 'DELETE',
    }),
  deleteBrowserlessToken: (): Promise<void> =>
    requestNoContent('/api/settings/services/browserless/token', {
      method: 'DELETE',
    }),
  saveSmtp: (input: SmtpSettingsInput): Promise<void> =>
    requestNoContent('/api/settings/services/smtp', {
      method: 'PUT',
      body: input,
    }),
  deleteSmtp: (): Promise<void> =>
    requestNoContent('/api/settings/services/smtp', {
      method: 'DELETE',
    }),
  deleteSmtpPassword: (): Promise<void> =>
    requestNoContent('/api/settings/services/smtp/password', {
      method: 'DELETE',
    }),
  updateKindle: (input: KindleSettings): Promise<void> =>
    requestNoContent('/api/settings/kindle', {
      method: 'PUT',
      body: input,
    }),
};

export const kindleApi = {
  sendNow: (): Promise<KindleSendRecord> =>
    item('/api/kindle/send', isKindleSendRecord, {
      method: 'POST',
    }),
  listSends: (): Promise<KindleSends> =>
    request('/api/kindle/sends', decodeKindleSends),
};
