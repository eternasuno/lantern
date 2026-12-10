import { describe, expect, it } from 'vitest';
import { historyStep } from '../src/routes/libraryHistory';
import type { RouteState } from '../src/state/scope';

const list: RouteState = {
  scope: { kind: 'feed', feedId: 'first' },
  articleId: null,
  unreadOnly: false,
};
const article: RouteState = { ...list, articleId: 'article' };
const listUrl = '/feed/first?all';
const articleUrl = '/feed/first/article?all';
const returnState = { returnTo: listUrl };

describe('library history', () => {
  it('records the list URL when opening an article from a list', () => {
    expect(historyStep(list, article, null, listUrl, false)).toEqual({
      kind: 'push',
      state: returnState,
    });
  });

  it('replaces the open article and preserves the entire history state', () => {
    const state = { ...returnState, extra: true };
    const nextArticle = { ...article, articleId: 'next' };
    const step = historyStep(article, nextArticle, state, articleUrl, false);

    expect(step.kind).toBe('replace');
    expect(step.kind === 'replace' && step.state).toBe(state);
  });

  it('goes back to the originating list after switching articles', () => {
    const opened = historyStep(list, article, null, listUrl, false);
    const nextArticle = { ...article, articleId: 'next' };
    const switched = historyStep(
      article,
      nextArticle,
      'state' in opened ? opened.state : undefined,
      articleUrl,
      false
    );

    expect(
      historyStep(
        nextArticle,
        list,
        'state' in switched ? switched.state : undefined,
        '/feed/first/next?all',
        false
      )
    ).toEqual({ kind: 'back' });
  });
});

describe('library history fallback', () => {
  it('pushes the originating list after showing the embedded webpage', () => {
    expect(historyStep(article, list, returnState, articleUrl, true)).toEqual({
      kind: 'push',
    });
  });

  it.each([
    ['a different unread filter', { ...list, unreadOnly: true }],
    [
      'a different scope',
      { ...list, scope: { kind: 'feed', feedId: 'second' } },
    ],
  ] satisfies Array<[string, RouteState]>)(
    'pushes for %s',
    (_label, target) => {
      expect(
        historyStep(article, target, returnState, articleUrl, false)
      ).toEqual({
        kind: 'push',
      });
    }
  );

  it.each([
    ['missing state', undefined],
    ['null state', null],
    ['primitive state', listUrl],
    ['missing returnTo', {}],
    ['non-string returnTo', { returnTo: 42 }],
    ['non-library returnTo', { returnTo: '/settings' }],
    ['article returnTo', { returnTo: articleUrl }],
  ])('pushes for %s', (_label, state) => {
    expect(historyStep(article, list, state, articleUrl, false)).toEqual({
      kind: 'push',
    });
  });

  it('pushes when leaving the library', () => {
    expect(historyStep(article, null, returnState, articleUrl, false)).toEqual({
      kind: 'push',
    });
  });

  it('pushes without a return marker when entering an article from outside the library', () => {
    expect(historyStep(null, article, null, '/settings', false)).toEqual({
      kind: 'push',
    });
  });
});
