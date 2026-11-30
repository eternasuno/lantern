import type { Accessor } from 'solid-js';
import { createSignal } from 'solid-js';

const wideViewport = window.matchMedia('(min-width: 64rem)');
const [wide, setWide] = createSignal(wideViewport.matches);

export const isWide: Accessor<boolean> = wide;

wideViewport.addEventListener('change', (event) => setWide(event.matches));
