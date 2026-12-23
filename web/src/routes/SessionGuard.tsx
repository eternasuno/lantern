import { useLocation, useNavigate } from '@solidjs/router';
import type { JSX } from '@solidjs/web';
import { createEffect, onSettled, Show, untrack } from 'solid-js';
import { t, translateErrorCode } from '../i18n';
import {
  checkSession,
  HOME_PATH,
  parseLibraryLocation,
  sanitizeNextPath,
  sessionErrorCode,
  sessionStatus,
  sidebarCollapsed,
} from '../state';
import { Button, Icon } from '../ui';
import { AppSkeleton } from './AppSkeleton';

interface SessionGuardProps {
  /** Placeholder shaped like the guarded page. */
  checking: JSX.Element;
  children?: JSX.Element;
}

/** Library placeholder for the pane the route opens. */
export function LibraryChecking(): JSX.Element {
  const location = useLocation();
  const articleOpen = (): boolean =>
    (parseLibraryLocation(location.pathname, location.search)?.articleId ??
      null) !== null;

  return (
    <AppSkeleton
      label={t('common.checkingSession')}
      articleOpen={articleOpen()}
      sidebarCollapsed={sidebarCollapsed()}
    />
  );
}

function GuardError(props: { onRetry: () => void }): JSX.Element {
  return (
    <div
      role="alert"
      class="flex min-h-dvh flex-col items-center justify-center gap-3 bg-base-100 px-4 text-center"
    >
      <Icon name="warning" size={24} class="text-error" />
      <p class="text-sm text-base-content/80">
        {translateErrorCode(sessionErrorCode() ?? 'NetworkError')}
      </p>
      <Button variant="secondary" size="sm" onClick={props.onRetry}>
        {t('common.retry')}
      </Button>
    </div>
  );
}

/**
 * `AC-AUTH-4` / `AC-AUTH-5`: every guarded route verifies the session cookie on entry. The first
 * check holds back the contents; once signed in, later entries render at once and recheck in the
 * background. Forwards unauthenticated visitors to `/login` with a validated relative
 * `?next=` target, keeping the current path and encoded query across sign-in.
 */
function SessionGuard(props: SessionGuardProps): JSX.Element {
  const location = useLocation();
  const navigate = useNavigate();

  onSettled(() => {
    if (untrack(sessionStatus) !== 'unauthenticated') void checkSession();
  });

  createEffect(
    () => sessionStatus(),
    (status) => {
      if (status !== 'unauthenticated') return;

      const next = untrack(() =>
        sanitizeNextPath(`${location.pathname}${location.search}`)
      );
      navigate(`/login?next=${encodeURIComponent(next)}`, { replace: true });
    }
  );

  return (
    <Show
      when={sessionStatus() === 'authenticated'}
      fallback={
        <Show when={sessionStatus() === 'error'} fallback={props.checking}>
          <GuardError onRetry={() => void checkSession()} />
        </Show>
      }
    >
      {props.children}
    </Show>
  );
}

/** Redirects `/` and the catch-all route to the library home on mount. */
export function RedirectToLibrary(): JSX.Element {
  const navigate = useNavigate();

  onSettled(() => {
    navigate(HOME_PATH, { replace: true });
  });

  return null;
}

/** Wraps a page component in the session guard (`AC-AUTH-4`). */
export function withSession(
  Child: () => JSX.Element,
  Checking: () => JSX.Element
): () => JSX.Element {
  return () => (
    <SessionGuard checking={<Checking />}>
      <Child />
    </SessionGuard>
  );
}
