import { type JSX, render } from '@solidjs/web';
import { flush } from 'solid-js';
import { afterEach, beforeEach, vi } from 'vitest';
import type { Feed, Folder, SavedPage } from '../../src/api';
import {
  AddLinkDialog,
  FolderNameDialog,
  type FolderNameDialogProps,
  SubscribeFeedDialog,
} from '../../src/components';
import { setLocale } from '../../src/i18n';
import { dismissToast } from '../../src/ui';

export const POST_URL = 'https://example.com/post';
export const FEED_URL = 'https://example.com/feed.xml';

const disposers: Array<() => void> = [];

export const mount = (component: () => JSX.Element): void => {
  const container = document.createElement('div');
  document.body.append(container);
  disposers.push(render(component, container));
  flush();
};

export const reset = (): void => {
  for (const dispose of disposers.splice(0)) dispose();
  document.body.innerHTML = '';
};

const settle = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, 0));
  flush();
};

export const text = (): string => document.body.textContent ?? '';

export const element = <T extends Element>(selector: string): T =>
  document.querySelector(selector) as T;

export const typeInto = (value: string, selector = 'input'): void => {
  const input = element<HTMLInputElement>(selector);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  flush();
};

export const submitAndSettle = async (): Promise<void> => {
  element<HTMLFormElement>('form').dispatchEvent(
    new Event('submit', { bubbles: true, cancelable: true })
  );
  flush();
  await settle();
};

export const selectOption = (value: string): void => {
  const select = element<HTMLSelectElement>('select');
  select.value = value;
  select.dispatchEvent(new Event('change', { bubbles: true }));
  flush();
};

export const textsOf = (selector: string): Array<string | null> =>
  Array.from(document.querySelectorAll(selector)).map(
    (item) => item.textContent
  );

export const savedPage = (overrides: Partial<SavedPage> = {}): SavedPage => ({
  id: 'page-1',
  url: POST_URL,
  title: 'Post',
  content: 'Body',
  read: false,
  ...overrides,
});
export const feed = (overrides: Partial<Feed> = {}): Feed => ({
  id: 'feed-1',
  url: FEED_URL,
  title: 'Go Blog',
  folderId: null,
  failureCount: 0,
  readerMode: 'default',
  order: 'newest',
  ...overrides,
});
export const folder = (id: string, name: string): Folder => ({ id, name });

export const FOLDERS = [folder('folder-1', 'Tech'), folder('folder-2', 'News')];
export const PREVIEW = {
  url: FEED_URL,
  title: 'Go Blog',
  description: 'Weekly Go links',
  titles: ['First post', 'Second post', 'Third post', 'Fourth post'],
};

const mockHandlers = () => ({
  onClose: vi.fn<() => void>(),
  onSaved: vi.fn<(value?: unknown) => void>(),
  onDuplicateFound: vi.fn<(value?: unknown) => void>(),
  onSubscribed: vi.fn<(value?: unknown) => void>(),
});

type Handlers = ReturnType<typeof mockHandlers>;

type FolderNameInput =
  | Pick<Extract<FolderNameDialogProps, { mode: 'create' }>, 'mode'>
  | Pick<
      Extract<FolderNameDialogProps, { mode: 'rename' }>,
      'mode' | 'initialName' | 'folderId'
    >;

beforeEach(() => {
  dismissToast();
  setLocale('zh-CN');
});

afterEach(() => {
  reset();
  dismissToast();
  vi.restoreAllMocks();
});

const runDialog = async <P extends object>(
  Dialog: (props: P) => JSX.Element,
  props: Omit<P, keyof Handlers>,
  input: string
) => {
  const handlers = mockHandlers();
  mount(() => Dialog({ ...props, ...handlers } as P));
  typeInto(input);
  await submitAndSettle();

  return handlers;
};

export const addLink = (url: string) =>
  runDialog(AddLinkDialog, { open: true }, url);

export const subscribe = (url: string, feeds: ReadonlyArray<Feed>) =>
  runDialog(
    SubscribeFeedDialog,
    { open: true, folders: FOLDERS, existingFeeds: feeds },
    url
  );

export const folderName = (props: FolderNameInput, name: string) =>
  runDialog(FolderNameDialog, props, name);
