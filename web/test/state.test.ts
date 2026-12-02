import { expect, it } from 'vitest';
import * as state from '../src/state';

it('compares scopes by kind and id', () => {
  expect(state.isSameScope({ kind: 'later' }, { kind: 'later' })).toBe(true);
  expect(state.isSameScope({ kind: 'later' }, { kind: 'all' })).toBe(false);
  expect(
    state.isSameScope(
      { kind: 'feed', feedId: 'a' },
      { kind: 'feed', feedId: 'a' }
    )
  ).toBe(true);
  expect(
    state.isSameScope(
      { kind: 'feed', feedId: 'a' },
      { kind: 'feed', feedId: 'b' }
    )
  ).toBe(false);
  expect(
    state.isSameScope(
      { kind: 'folder', folderId: 'a' },
      { kind: 'folder', folderId: 'b' }
    )
  ).toBe(false);
  expect(
    state.isSameScope(
      { kind: 'feed', feedId: 'a' },
      { kind: 'folder', folderId: 'a' }
    )
  ).toBe(false);
});

it('builds library URLs with an optional article and ?all flag', () => {
  expect(state.buildLibraryUrl({ kind: 'later' })).toBe('/later');
  expect(state.buildLibraryUrl({ kind: 'folder', folderId: 'x' })).toBe(
    '/folder/x'
  );
  expect(state.buildLibraryUrl({ kind: 'later' }, { articleId: 'p1' })).toBe(
    '/later/p1'
  );
  expect(state.buildLibraryUrl({ kind: 'all' }, { unreadOnly: false })).toBe(
    '/all?all'
  );
  expect(
    state.buildLibraryUrl(
      { kind: 'all' },
      { articleId: 'i1', unreadOnly: false }
    )
  ).toBe('/all/i1?all');
  expect(
    state.buildLibraryUrl({ kind: 'feed', feedId: 'f 1' }, { articleId: 'i2' })
  ).toBe('/feed/f%201/i2');
  expect(state.buildLibraryUrl({ kind: 'later' }, { unreadOnly: true })).toBe(
    '/later'
  );
  expect(state.buildLibraryUrl({ kind: 'later' }, { articleId: '' })).toBe(
    '/later'
  );
});
