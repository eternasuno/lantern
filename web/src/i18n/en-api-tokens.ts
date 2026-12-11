import type { zhApiTokens } from './zh-api-tokens';

export const enApiTokens: typeof zhApiTokens = {
  heading: 'API tokens',
  hint: 'External apps use a token to call the Lantern API, for example to add links to Read Later.',
  empty: 'No tokens yet',
  count: '{{count}} / 20',
  createdAt: 'Created {{date}}',
  create: 'Generate token',
  limitHint: 'You can have up to 20 tokens. Revoke unused tokens first.',
  revoke: 'Revoke',
  revokeLabel: 'Revoke token “{{name}}”',
  revokeConfirm:
    'Revoke token “{{name}}”? Apps using it can no longer call the API.',
  revokedToast: 'Token revoked',
  dialogTitle: 'Generate token',
  nameLabel: 'Name',
  namePlaceholder: 'e.g. iPhone Shortcuts',
  submit: 'Generate',
  creating: 'Generating…',
  createdTitle: 'Token generated',
  createdWarning:
    'Copy it now and keep it safe. You will not be able to see it again.',
  tokenLabel: 'Token',
  copy: 'Copy',
  copiedToast: 'Copied',
  copyFailed: 'Copy failed. Select the token and copy it manually.',
  done: 'Done',
  usageHeading: 'Usage example',
  usageHint: 'Add a link to Read Later with a token:',
};
