import type { RouteState } from '../state/scope';
import { isSameScope, parseLibraryLocation } from '../state/scope';

type HistoryStep =
  | { kind: 'push'; state?: { returnTo: string } }
  | { kind: 'replace'; state: unknown }
  | { kind: 'back' };

const parseReturnList = (state: unknown): RouteState | null => {
  if (
    typeof state !== 'object' ||
    state === null ||
    !('returnTo' in state) ||
    typeof state.returnTo !== 'string'
  ) {
    return null;
  }

  const { returnTo } = state;
  const queryStart = returnTo.indexOf('?');
  const pathname = queryStart < 0 ? returnTo : returnTo.slice(0, queryStart);
  const search = queryStart < 0 ? '' : returnTo.slice(queryStart);
  return parseLibraryLocation(pathname, search);
};

export const historyStep = (
  current: RouteState | null,
  target: RouteState | null,
  state: unknown,
  currentUrl: string,
  framed: boolean
): HistoryStep => {
  if (target?.articleId != null) {
    if (current?.articleId != null) return { kind: 'replace', state };
    if (current) return { kind: 'push', state: { returnTo: currentUrl } };
  }

  const returningToList =
    target?.articleId === null && current?.articleId != null;
  if (framed || !returningToList) return { kind: 'push' };

  const list = parseReturnList(state);
  const matchesOrigin =
    list?.articleId === null &&
    isSameScope(list.scope, target.scope) &&
    list.unreadOnly === target.unreadOnly;

  return { kind: matchesOrigin ? 'back' : 'push' };
};
