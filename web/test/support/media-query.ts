import { onTestFinished } from 'vitest';

const WIDE_QUERY = '(min-width: 64rem)';

export const installMediaQuery = (initialWide = true) => {
  const original = window.matchMedia;
  const query = new EventTarget();
  let wide = initialWide;
  const mediaQuery = Object.assign(query, {
    media: WIDE_QUERY,
    onchange: null,
    addListener: (listener: EventListener) =>
      query.addEventListener('change', listener),
    removeListener: (listener: EventListener) =>
      query.removeEventListener('change', listener),
  });
  Object.defineProperty(mediaQuery, 'matches', { get: () => wide });
  window.matchMedia = (media) =>
    media === WIDE_QUERY ? (mediaQuery as MediaQueryList) : original(media);
  onTestFinished(() => {
    window.matchMedia = original;
  });

  return {
    setWide: (matches: boolean): void => {
      if (matches === wide) return;

      wide = matches;
      query.dispatchEvent(
        Object.assign(new Event('change'), { matches, media: WIDE_QUERY })
      );
    },
  };
};
