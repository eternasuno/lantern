import { beforeEach, expect, it, onTestFinished, vi } from 'vitest';
import { createAppHarness, json } from './support/app-harness';
import { installMediaQuery } from './support/media-query';
import { makePage, savedOrder, uuid } from './support/state-fixture';
import { installResizeObserver } from './support/virtual-helpers';

const app = createAppHarness();

let media: ReturnType<typeof installMediaQuery>;

beforeEach(() => {
  // Viewport reads matchMedia when the app harness imports the state module.
  media = installMediaQuery();
});

app.installHarnessLifecycle();

const LIST_ROUTE = '/later?all';

const ROW_HEIGHT = 136;

const VIEWPORT_HEIGHT = 320;

const BOUNDARY = uuid(2000);

const LIVE_BOUNDARY = uuid(2001);

const pages = (first: number, count: number) =>
  Array.from({ length: count }, (_, index) => {
    const number = first - index;

    return makePage({
      id: uuid(number),
      title: `Article ${number}`,
      read: true,
    });
  });

const mockPages = () => {
  const initial = pages(100, 60);
  const inserted = pages(160, 60);
  const byId = new Map(
    [...initial, ...inserted].map((page) => [page.id, page])
  );
  const batches: Array<Array<string>> = [];
  let order = savedOrder(initial, BOUNDARY);
  app.respond((url) => {
    const [path, search] = url.split('?');
    if (path === '/api/saved-pages/order') return json(order);

    if (path === '/api/saved-pages') {
      const ids = new URLSearchParams(search).get('ids')?.split(',');
      if (ids === undefined) return undefined;

      batches.push(ids);

      return json({ items: ids.map((id) => byId.get(id)) });
    }

    const page = byId.get(path.slice('/api/saved-pages/'.length));
    if (path.startsWith('/api/saved-pages/') && page !== undefined) {
      return json({ item: page });
    }
  });

  return {
    initial,
    inserted,
    batches,
    replaceOrder: () => {
      order = savedOrder([...inserted, ...initial], LIVE_BOUNDARY);
    },
  };
};

const requireElement = <T extends HTMLElement>(
  root: ParentNode,
  selector: string
): T => {
  const element = root.querySelector<T>(selector);
  if (element === null) throw new Error(`Missing ${selector}`);

  return element;
};

const isListScroller = (element: HTMLElement): boolean =>
  element.classList.contains('overflow-y-auto') &&
  element.closest('[data-panel="list"]') !== null;

const installMetrics = (): void => {
  installResizeObserver();
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return isListScroller(this) ? VIEWPORT_HEIGHT : 0;
    }
  );
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return this.hasAttribute('data-index') ? ROW_HEIGHT : this.clientHeight;
    }
  );
  vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return isListScroller(this)
        ? Math.max(
            this.clientHeight,
            Number.parseFloat(
              this.firstElementChild
                ?.getAttribute('style')
                ?.match(/height:\s*([\d.]+)px/)?.[1] ?? '0'
            )
          )
        : 0;
    }
  );
  const prototype = HTMLElement.prototype;
  const original = Object.getOwnPropertyDescriptor(prototype, 'scrollTo');
  Object.defineProperty(prototype, 'scrollTo', {
    configurable: true,
    value: function (this: HTMLElement, { top = 0 }: ScrollToOptions) {
      if (!isListScroller(this)) return;

      const next = Math.min(top, this.scrollHeight - this.clientHeight);
      if (this.scrollTop === next) return;

      this.scrollTop = next;
      requestAnimationFrame(() => this.dispatchEvent(new Event('scroll')));
    },
  });
  onTestFinished(() => {
    if (original === undefined) Reflect.deleteProperty(prototype, 'scrollTo');
    else Object.defineProperty(prototype, 'scrollTo', original);
  });
};

const settle = async (): Promise<void> => {
  await app.settle();
  await vi.advanceTimersToNextFrame();
  await app.settle();
};

const mountLibrary = async (wide: boolean) => {
  media.setWide(wide);
  vi.useFakeTimers({
    toFake: ['requestAnimationFrame', 'cancelAnimationFrame'],
  });
  onTestFinished(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });
  installMetrics();
  const data = mockPages();
  const { container, history } = app.mountApp(LIST_ROUTE);
  await settle();

  return {
    ...data,
    media,
    history,
    list: requireElement(container, '[data-panel="list"]'),
    reader: requireElement(container, '[data-panel="reader"]'),
    sidebar: requireElement(container, '[data-panel="sidebar"]'),
  };
};

type Library = Awaited<ReturnType<typeof mountLibrary>>;

const scrollerIn = (list: HTMLElement): HTMLElement =>
  requireElement(list, '.overflow-y-auto');

const rowLink = (list: HTMLElement, id: string): HTMLAnchorElement =>
  requireElement(list, `[data-index] a[href="/later/${id}?all"]`);

const readerButton = (library: Library, label: string): HTMLButtonElement =>
  requireElement(library.reader, `button[aria-label="${label}"]`);

const rowTop = (list: HTMLElement, row: HTMLElement): number =>
  Number.parseFloat(row.style.transform.slice('translateY('.length)) -
  scrollerIn(list).scrollTop;

const visibleRows = (list: HTMLElement): Array<HTMLElement> =>
  Array.from(list.querySelectorAll<HTMLElement>('[data-index]')).filter(
    (row) => {
      const top = rowTop(list, row);

      return top < VIEWPORT_HEIGHT && top + row.offsetHeight > 0;
    }
  );

const scrollToAnchor = async (list: HTMLElement): Promise<void> => {
  const scroller = scrollerIn(list);
  scroller.scrollTop = 35 * ROW_HEIGHT + 24;
  scroller.dispatchEvent(new Event('scroll'));
  await settle();
};

const expectHidden = (list: HTMLElement): void => {
  expect(list.classList.contains('hidden')).toBe(true);
  expect(list.querySelectorAll('[data-index]')).toHaveLength(0);
};

const openArticle = async (library: Library, index: number): Promise<void> => {
  rowLink(library.list, library.initial[index].id).click();
  await settle();
  expect(library.reader.textContent).toContain(library.initial[index].title);
};

const backToList = async (library: Library): Promise<void> => {
  readerButton(library, '返回文章列表').click();
  await settle();
};

it('unmounts the narrow list and reveals the last article read after Next', async () => {
  const library = await mountLibrary(false);
  const { list, reader, initial } = library;
  expect(list.querySelectorAll('[data-index]').length).toBeGreaterThan(0);
  await openArticle(library, 1);
  expectHidden(list);

  for (const article of initial.slice(2, 6)) {
    readerButton(library, '下一篇').click();
    await settle();
    expect(reader.textContent).toContain(article.title);
    expectHidden(list);
  }

  await backToList(library);

  expect(list.classList.contains('hidden')).toBe(false);
  const row = requireElement<HTMLElement>(
    list,
    `[data-index]:has(a[href="/later/${initial[5].id}?all"])`
  );
  expect(rowTop(list, row) + row.offsetHeight).toBe(VIEWPORT_HEIGHT);
});

it('fetches the restored window first after a live insertion while hidden', async () => {
  const library = await mountLibrary(false);
  const { list, initial, inserted, batches } = library;
  await scrollToAnchor(list);
  const [anchor] = visibleRows(list);
  expect(anchor.contains(rowLink(list, initial[35].id))).toBe(true);
  const offset = rowTop(list, anchor);
  expect(offset).toBe(-24);
  await openArticle(library, 36);
  expectHidden(list);
  batches.length = 0;

  library.replaceOrder();
  document.dispatchEvent(new Event('visibilitychange'));
  await settle();
  expect(app.modules.state.listBoundary()).toBe(LIVE_BOUNDARY);
  expect(batches).toHaveLength(0);

  await backToList(library);

  const rows = visibleRows(list);
  expect(rows[0].contains(rowLink(list, initial[35].id))).toBe(true);
  expect(rowTop(list, rows[0])).toBe(offset);
  const ids = rows.map((row) =>
    requireElement<HTMLAnchorElement>(row, 'a').pathname.split('/').at(-1)
  );
  expect(batches[0]).toEqual(expect.arrayContaining(ids));
  expect(batches[0]).not.toContain(inserted[0].id);
});

it('moves focus to the reader on breakpoint hide and restores the wide list offset', async () => {
  const library = await mountLibrary(true);
  const { list, reader, initial, media } = library;
  await scrollToAnchor(list);
  await openArticle(library, 36);
  const [anchor] = visibleRows(list);
  expect(anchor.contains(rowLink(list, initial[35].id))).toBe(true);
  const offset = rowTop(list, anchor);
  expect(offset).toBe(-24);
  const link = rowLink(list, initial[36].id);
  link.focus();
  expect(document.activeElement).toBe(link);

  media.setWide(false);
  await settle();
  expectHidden(list);
  expect(document.activeElement).toBe(reader);

  media.setWide(true);
  await settle();

  const [restored] = visibleRows(list);
  expect(restored.contains(rowLink(list, initial[35].id))).toBe(true);
  expect(rowTop(list, restored)).toBe(offset);
});

it('returns focus from the keyboard-activated Back button to the narrow list', async () => {
  const library = await mountLibrary(false);
  await openArticle(library, 1);
  expectHidden(library.list);
  const back = readerButton(library, '返回文章列表');
  back.focus();
  expect(document.activeElement).toBe(back);

  // jsdom does not synthesize a native button click from Enter.
  back.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 0 }));
  await settle();

  expect(back.isConnected).toBe(false);
  expect(library.list.contains(document.activeElement)).toBe(true);
});

it('leaves focus on the page after an ordinary blur when the list hides', async () => {
  const library = await mountLibrary(true);
  await openArticle(library, 1);
  const next = readerButton(library, '下一篇');
  next.focus();
  next.blur();
  await settle();
  expect(document.activeElement).toBe(document.body);

  library.media.setWide(false);
  await settle();

  expectHidden(library.list);
  expect(next.isConnected).toBe(true);
  expect(document.activeElement).toBe(document.body);
});

it('leaves focus in the open dialog when a route change hides and shows the list', async () => {
  const library = await mountLibrary(false);
  const { history, list, sidebar, initial } = library;
  requireElement(sidebar, 'button[aria-label="新增 RSS 订阅"]').click();
  await settle();
  const field = requireElement(document, '[role="dialog"] input');
  expect(document.activeElement).toBe(field);

  history.set({ value: `/later/${initial[1].id}?all` });
  await settle();
  expectHidden(list);
  expect(document.activeElement).toBe(field);

  history.set({ value: LIST_ROUTE });
  await settle();
  expect(list.classList.contains('hidden')).toBe(false);
  expect(document.activeElement).toBe(field);
});
