import type { JSX } from '@solidjs/web';
import { createEffect, createSignal, For, Show } from 'solid-js';
import { t } from '../i18n';
import {
  adjacentArticleIds,
  displayMode,
  isWide,
  type LibraryArticle,
  type ReaderLineWidth,
  readerAppearance,
  readerFullscreen,
} from '../state';
import { Icon } from '../ui';
import { EmbeddedWebpageFrame } from './EmbeddedWebpageFrame';
import { ReaderArticleHeader, ReaderStoredBody } from './ReaderArticle';
import { ReaderToolbar } from './ReaderToolbar';
import { goToAdjacentArticle } from './readerActions';
import { bindReaderGestures } from './readerGestureBinding';
import { PULL, SWIPE } from './readerGestures';
import type { ReaderNav } from './readerNav';

interface ReaderViewProps {
  article: LibraryArticle;
  nav: ReaderNav;
  onDelete: () => void;
}

const LINE_WIDTH_CLASSES: Record<ReaderLineWidth, string> = {
  narrow: 'max-w-3xl px-7 sm:px-6',
  medium: 'max-w-5xl px-7 sm:px-6 lg:px-8',
  wide: 'max-w-none px-7 sm:px-6 lg:px-10',
};

const SKELETON_PARAGRAPHS = [
  ['w-full', 'w-full', 'w-11/12', 'w-3/5'],
  ['w-full', 'w-11/12', 'w-full', 'w-4/5'],
  ['w-full', 'w-full', 'w-2/3'],
];

/** Loading placeholder shaped like {@link ReaderView}: toolbar strip, header, paragraphs. */
export function ReaderSkeleton(props: { label: string }): JSX.Element {
  return (
    <div
      role="status"
      aria-label={props.label}
      class="flex h-full min-h-0 w-full flex-col overflow-hidden"
    >
      <div
        aria-hidden="true"
        class="flex min-h-13 items-center gap-1 border-b border-base-300 px-2 py-1.5"
      >
        <div class="skeleton size-8 rounded-field" />
        <div class="skeleton size-8 rounded-field" />
        <span class="flex-1" />
        <div class="skeleton size-8 rounded-field" />
        <div class="skeleton size-8 rounded-field" />
        <div class="skeleton size-8 rounded-field" />
      </div>
      <div
        aria-hidden="true"
        class={[
          'mx-auto flex w-full flex-col gap-4 py-5',
          LINE_WIDTH_CLASSES[readerAppearance().lineWidth],
        ]}
      >
        <div class="flex flex-col gap-3">
          <div class="flex items-center gap-2">
            <div class="skeleton size-4 rounded-full" />
            <div class="skeleton h-3.5 w-32" />
          </div>
          <div class="flex flex-col gap-2 py-1">
            <div class="skeleton h-8 w-11/12 sm:h-9" />
            <div class="skeleton h-8 w-1/2 sm:h-9" />
          </div>
          <div class="skeleton h-3 w-40" />
        </div>
        <For each={SKELETON_PARAGRAPHS}>
          {(lines) => (
            <div class="flex flex-col gap-2.5 pt-2">
              <For each={lines}>
                {(width) => <div class={['skeleton h-4', width]} />}
              </For>
            </div>
          )}
        </For>
      </div>
    </div>
  );
}

type ReaderGestureVisuals = {
  swipeOffset: () => number;
  swipeDragging: () => boolean;
  pull: () => number;
  paneWidth: () => number;
};

function useReaderGestures(
  props: ReaderViewProps,
  scrollRef: () => HTMLDivElement | undefined,
  embeddedUrl: () => string | false | undefined
): ReaderGestureVisuals {
  const [swipeOffset, setSwipeOffset] = createSignal(0, {
    name: 'readerSwipeOffset',
  });
  const [swipeDragging, setSwipeDragging] = createSignal(false, {
    name: 'readerSwipeDragging',
  });
  const [pull, setPull] = createSignal(0, { name: 'readerPull' });

  createEffect(
    () => ({
      scroller: embeddedUrl() ? undefined : scrollRef(),
      id: props.article.id,
    }),
    ({ scroller }) => {
      setSwipeOffset(0);
      setSwipeDragging(false);
      setPull(0);
      if (!scroller) return;

      return bindReaderGestures(scroller, {
        swipeEnabled: () => !isWide() || readerFullscreen(),
        hasNext: () => adjacentArticleIds().nextId !== null,
        onSwipe: (offset, dragging) => {
          setSwipeOffset(offset);
          setSwipeDragging(dragging);
        },
        onPull: setPull,
        onBack: () => props.nav.onNavigate(props.nav.listUrl()),
        onNext: () => goToAdjacentArticle(props.nav, 'nextId'),
      });
    },
    { name: 'readerGestureBinding' }
  );

  return {
    swipeOffset,
    swipeDragging,
    pull,
    paneWidth: () => scrollRef()?.clientWidth ?? 0,
  };
}

function ReaderPullHint(props: {
  gestures: ReaderGestureVisuals;
}): JSX.Element {
  const pull = () => props.gestures.pull();
  const ready = () => pull() >= PULL.threshold;

  return (
    <Show when={pull() > 0}>
      <div
        aria-hidden="true"
        class="pointer-events-none absolute inset-x-0 bottom-0 flex justify-center pb-[calc(0.75rem+env(safe-area-inset-bottom))]"
        style={{ opacity: Math.min(1, pull() / PULL.threshold) }}
      >
        <div
          class={[
            'mx-3 flex items-center gap-1.5 rounded-full bg-base-200 px-3 py-1.5 text-sm shadow',
            ready() ? 'text-primary' : 'text-base-content/70',
          ]}
        >
          <Icon name="chevron-up" size={16} />
          {t(ready() ? 'reader.releaseForNext' : 'reader.pullForNext')}
        </div>
      </div>
    </Show>
  );
}

function ReaderSwipeHint(props: {
  gestures: ReaderGestureVisuals;
}): JSX.Element {
  const offset = () => props.gestures.swipeOffset();
  const back = () => offset() > 0;
  const visible = () =>
    props.gestures.swipeDragging() &&
    offset() !== 0 &&
    (back() || adjacentArticleIds().nextId !== null);
  const progress = () =>
    Math.min(
      1,
      Math.abs(offset()) / (SWIPE.commitFraction * props.gestures.paneWidth())
    );

  return (
    <Show when={visible()}>
      <div
        aria-hidden="true"
        class={[
          'pointer-events-none absolute inset-y-0 flex items-center px-3',
          back() ? 'left-0' : 'right-0',
        ]}
        style={{ opacity: progress() }}
      >
        <div
          class={[
            'flex size-10 items-center justify-center rounded-full bg-base-200 shadow',
            progress() >= 1 ? 'text-primary' : 'text-base-content/70',
          ]}
        >
          <Icon name={back() ? 'arrow-left' : 'arrow-right'} size={20} />
        </div>
      </div>
    </Show>
  );
}

function ReaderGestureArticle(props: {
  article: LibraryArticle;
  gestures: ReaderGestureVisuals;
}): JSX.Element {
  const offset = () => props.gestures.swipeOffset();

  return (
    <Show when={props.article.id || null} keyed>
      {(articleId) => (
        <div class="flex min-h-full flex-col animate-fade-in">
          <article
            data-article-id={articleId}
            class={[
              'mx-auto flex w-full flex-1 flex-col gap-4 py-5',
              LINE_WIDTH_CLASSES[readerAppearance().lineWidth],
              {
                'transition-transform duration-200 ease-standard':
                  !props.gestures.swipeDragging(),
              },
            ]}
            style={{
              transform:
                offset() === 0 ? undefined : `translate3d(${offset()}px, 0, 0)`,
            }}
          >
            <ReaderArticleHeader article={props.article} />
            <ReaderStoredBody article={props.article} />
          </article>
        </div>
      )}
    </Show>
  );
}

/** The open-article column: action bar above the scrollable article body. */
export function ReaderView(props: ReaderViewProps): JSX.Element {
  const [scrollRef, setScrollRef] = createSignal<HTMLDivElement | undefined>(
    undefined,
    {
      name: 'readerScroller',
    }
  );
  const [scrolled, setScrolled] = createSignal(false);
  const embeddedUrl = () => displayMode() === 'embedded' && props.article.url;
  const gestures = useReaderGestures(props, scrollRef, embeddedUrl);

  createEffect(
    () => ({
      scroller: embeddedUrl() ? undefined : scrollRef(),
      id: props.article.id,
      mode: displayMode(),
    }),
    ({ scroller }) => {
      if (scroller) scroller.scrollTop = 0;
      setScrolled(false);
    }
  );

  return (
    <div class="relative flex h-full min-h-0 w-full flex-col">
      <ReaderToolbar
        article={props.article}
        nav={props.nav}
        scrolled={scrolled()}
        onDelete={props.onDelete}
      />
      <Show
        when={embeddedUrl()}
        fallback={
          <>
            <div
              ref={setScrollRef}
              class="min-h-0 w-full flex-1 overflow-x-hidden overflow-y-auto overscroll-contain"
              onScroll={(event) =>
                setScrolled(event.currentTarget.scrollTop > 4)
              }
            >
              <ReaderGestureArticle
                article={props.article}
                gestures={gestures}
              />
            </div>
            <ReaderPullHint gestures={gestures} />
            <ReaderSwipeHint gestures={gestures} />
          </>
        }
      >
        {(url) => (
          <EmbeddedWebpageFrame url={url()} title={props.article.title} />
        )}
      </Show>
    </div>
  );
}
