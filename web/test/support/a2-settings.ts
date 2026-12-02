import type { KindleSettingsView, Settings } from '../../src/api';

export const kindleSettings: KindleSettingsView = {
  kindleEmail: 'k@b',
  language: 'zh',
};

export const settingsWithoutBrowserless: Settings = {
  retention: 50,
  smtp: {
    senderEmail: 'a@b',
    host: 'h',
    port: 465,
    security: 'tls',
    passwordConfigured: false,
  },
  kindle: kindleSettings,
};

export const browserlessUrl = 'https://browserless.example.com';

export const settingsWithBrowserless: Settings = {
  ...settingsWithoutBrowserless,
  browserless: {
    url: browserlessUrl,
    tokenConfigured: true,
    residentialProxy: false,
  },
};
