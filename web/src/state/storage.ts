/** Safe wrappers around `window.localStorage` that never throw (private mode, blocked cookies, quota). */

export const getItem = (key: string): string | null => {
  try {
    return window.localStorage?.getItem(key) ?? null;
  } catch {
    return null;
  }
};

export const setItem = (key: string, value: string): void => {
  try {
    window.localStorage?.setItem(key, value);
  } catch {
    // Storage may be unavailable (private mode / quota); keep value in memory.
  }
};

export const removeItem = (key: string): void => {
  try {
    window.localStorage?.removeItem(key);
  } catch {
    // Storage may be unavailable; ignore removal failure.
  }
};
