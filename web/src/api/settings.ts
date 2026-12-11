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
  RequestCallOptions,
  Settings,
  SmtpSettingsInput,
} from './types';

const TOKENS_PATH = '/api/settings/tokens';

export const settingsApi = {
  listTokens: (options?: RequestCallOptions): Promise<Array<ApiToken>> =>
    request(TOKENS_PATH, decodeApiTokens, options),
  createToken: (name: string): Promise<{ item: ApiToken; token: string }> =>
    request(TOKENS_PATH, decodeCreatedApiToken, {
      method: 'POST',
      body: { name },
    }),
  deleteToken: (id: string): Promise<void> =>
    requestNoContent(`${TOKENS_PATH}/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  get: (options?: RequestCallOptions): Promise<Settings> =>
    request('/api/settings', decodeSettings, options),
  updateRetention: (
    retention: number,
    options?: RequestCallOptions
  ): Promise<void> =>
    requestNoContent('/api/settings/retention', {
      ...options,
      method: 'PUT',
      body: { retention },
    }),
  saveBrowserless: (
    input: BrowserlessSettingsInput,
    options?: RequestCallOptions
  ): Promise<void> =>
    requestNoContent('/api/settings/services/browserless', {
      ...options,
      method: 'PUT',
      body: input,
    }),
  deleteBrowserless: (options?: RequestCallOptions): Promise<void> =>
    requestNoContent('/api/settings/services/browserless', {
      ...options,
      method: 'DELETE',
    }),
  deleteBrowserlessToken: (options?: RequestCallOptions): Promise<void> =>
    requestNoContent('/api/settings/services/browserless/token', {
      ...options,
      method: 'DELETE',
    }),
  saveSmtp: (
    input: SmtpSettingsInput,
    options?: RequestCallOptions
  ): Promise<void> =>
    requestNoContent('/api/settings/services/smtp', {
      ...options,
      method: 'PUT',
      body: input,
    }),
  deleteSmtp: (options?: RequestCallOptions): Promise<void> =>
    requestNoContent('/api/settings/services/smtp', {
      ...options,
      method: 'DELETE',
    }),
  deleteSmtpPassword: (options?: RequestCallOptions): Promise<void> =>
    requestNoContent('/api/settings/services/smtp/password', {
      ...options,
      method: 'DELETE',
    }),
  updateKindle: (
    input: KindleSettings,
    options?: RequestCallOptions
  ): Promise<void> =>
    requestNoContent('/api/settings/kindle', {
      ...options,
      method: 'PUT',
      body: input,
    }),
};

export const kindleApi = {
  sendNow: (options?: RequestCallOptions): Promise<KindleSendRecord> =>
    item('/api/kindle/send', isKindleSendRecord, {
      ...options,
      method: 'POST',
    }),
  listSends: (options?: RequestCallOptions): Promise<KindleSends> =>
    request('/api/kindle/sends', decodeKindleSends, options),
};
