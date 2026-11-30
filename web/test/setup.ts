if (typeof window !== 'undefined') {
  window.matchMedia = (media): MediaQueryList => ({
    media,
    matches: true,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => true,
  });
}
