import type { JSX } from '@solidjs/web';
import { For } from 'solid-js';

export type IconName = keyof typeof SHAPES;

interface IconProps {
  name: IconName;
  size: number;
  strokeWidth?: number;
  class?: string;
}

type IconShape =
  | { kind: 'path'; d: string }
  | { kind: 'circle'; cx: number; cy: number; r: number; filled?: boolean }
  | {
      kind: 'rect';
      x: number;
      y: number;
      width: number;
      height: number;
      rx: number;
    };

const p = (d: string): IconShape => ({ kind: 'path', d });

const c = (cx: number, cy: number, r: number, filled = false): IconShape => ({
  kind: 'circle',
  cx,
  cy,
  r,
  filled,
});

const rect = (
  x: number,
  y: number,
  width: number,
  height: number
): IconShape => ({
  kind: 'rect',
  x,
  y,
  width,
  height,
  rx: 2,
});

const SHAPES = {
  key: [
    p('m15.5 7.5 1 1'),
    p('M17 2a5 5 0 0 0-4.6 7L2 19.4V22h3v-3h3v-3h3l4-4a5 5 0 1 0 2-10Z'),
  ],
  plus: [p('M5 12h14'), p('M12 5v14')],
  dots: [c(12, 5, 1), c(12, 12, 1), c(12, 19, 1)],
  rss: [
    p('M4 11a9 9 0 0 1 9 9'),
    p('M4 4a16 16 0 0 1 16 16'),
    c(5, 19, 1, true),
  ],
  bookmark: [p('m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z')],
  layers: [p('m12 3 9 5-9 5-9-5 9-5z'), p('m3 12 9 5 9-5'), p('m3 16 9 5 9-5')],
  lantern: [
    p('M12 1.5V4'),
    p('M6.5 8C7.5 5.5 9.5 4 12 4s4.5 1.5 5.5 4z'),
    p('M8 8v10'),
    p('M16 8v10'),
    p('M6 18h12l1 3.5H5z'),
    p('M12 10.5c1.3 1.4 1.7 2.2 1.7 3a1.7 1.7 0 0 1-3.4 0c0-.8.4-1.6 1.7-3z'),
  ],
  settings: [
    p(
      'M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z'
    ),
    c(12, 12, 3),
  ],
  check: [p('M20 6 9 17l-5-5')],
  warning: [
    p(
      'm21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3'
    ),
    p('M12 9v4'),
    p('M12 17h.01'),
  ],
  'chevron-right': [p('m9 18 6-6-6-6')],
  'chevron-down': [p('m6 9 6 6 6-6')],
  'chevron-up': [p('m18 15-6-6-6 6')],
  circle: [c(12, 12, 7)],
  'circle-filled': [c(12, 12, 7, true)],
  'arrow-up': [p('m5 12 7-7 7 7'), p('M12 19V5')],
  'arrow-down': [p('m5 12 7 7 7-7'), p('M12 5v14')],
  'arrow-left': [p('m12 19-7-7 7-7'), p('M19 12H5')],
  'arrow-right': [p('m12 5 7 7-7 7'), p('M5 12h14')],
  'external-link': [
    p('M15 3h6v6'),
    p('M10 14 21 3'),
    p('M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6'),
  ],
  trash: [
    p('M3 6h18'),
    p('M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6'),
    p('M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2'),
    p('M10 11v6'),
    p('M14 11v6'),
  ],
  extract: [
    p('M3 7V5a2 2 0 0 1 2-2h2'),
    p('M17 3h2a2 2 0 0 1 2 2v2'),
    p('M21 17v2a2 2 0 0 1-2 2h-2'),
    p('M7 21H5a2 2 0 0 1-2-2v-2'),
    p('M7 8h8'),
    p('M7 12h10'),
    p('M7 16h6'),
  ],
  globe: [
    c(12, 12, 10),
    p('M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20'),
    p('M2 12h20'),
  ],
  close: [p('M18 6 6 18'), p('m6 6 12 12')],
  mail: [rect(2, 4, 20, 16), p('m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7')],
  refresh: [
    p('M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8'),
    p('M21 3v5h-5'),
  ],
  user: [
    c(12, 12, 10),
    c(12, 10, 3),
    p('M7 20.662V19a2 2 0 0 1 2-2h6a2 2 0 0 1 2 2v1.662'),
  ],
  typography: [
    p('m15 16 2.536-7.328a1.02 1.02 1 0 1 1.928 0L22 16'),
    p('M15.697 14h5.606'),
    p('m2 16 4.039-9.69a.5.5 0 0 1 .923 0L11 16'),
    p('M3.304 13h6.392'),
  ],
  sidebar: [rect(3, 3, 18, 18), p('M9 3v18'), p('m16 15-3-3 3-3')],
  'sidebar-open': [rect(3, 3, 18, 18), p('M9 3v18'), p('m14 9 3 3-3 3')],
  logout: [
    p('M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4'),
    p('m16 17 5-5-5-5'),
    p('M21 12H9'),
  ],
  sort: [
    p('M12 6v6l2 1'),
    p('M12.337 21.994a10 10 0 1 1 9.588-8.767'),
    p('m14 18 4 4 4-4'),
    p('M18 14v8'),
  ],
  folder: [
    p(
      'M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z'
    ),
  ],
  pencil: [
    p(
      'M21.17 6.81a1 1 0 0 0-3.98-3.98L3.84 16.17a2 2 0 0 0-.5.83l-1.32 4.35a.5.5 0 0 0 .62.62l4.35-1.32a2 2 0 0 0 .83-.5z'
    ),
    p('m15 5 4 4'),
  ],
  layout: [rect(3, 3, 18, 18), p('M3 9h18'), p('M9 21V9')],
  compass: [
    p(
      'm16.24 7.76-1.804 5.411a2 2 0 0 1-1.265 1.265L7.76 16.24l1.804-5.411a2 2 0 0 1 1.265-1.265z'
    ),
    c(12, 12, 10),
  ],
  'check-double': [p('M18 6 7 17l-5-5'), p('m22 10-7.5 7.5L13 16')],
  fullscreen: [
    p('m15 15 6 6'),
    p('m15 9 6-6'),
    p('M21 16v5h-5'),
    p('M21 8V3h-5'),
    p('M3 16v5h5'),
    p('m3 21 6-6'),
    p('M3 8V3h5'),
    p('M9 9 3 3'),
  ],
  book: [
    p(
      'M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H19a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H6.5a1 1 0 0 1 0-5H20'
    ),
  ],
  'check-up': [p('M 18 6 L 7 17 l -5 -5 M 18 18 V 11 M 15 14 L 18 11 L 21 14')],
} satisfies Record<string, Array<IconShape>>;

function renderShape(shape: IconShape): JSX.Element {
  if (shape.kind === 'circle') {
    return (
      <circle
        cx={shape.cx}
        cy={shape.cy}
        r={shape.r}
        fill={shape.filled ? 'currentColor' : 'none'}
        stroke={shape.filled ? 'none' : undefined}
      />
    );
  }
  if (shape.kind === 'rect') {
    return (
      <rect
        x={shape.x}
        y={shape.y}
        width={shape.width}
        height={shape.height}
        rx={shape.rx}
      />
    );
  }
  return <path d={shape.d} />;
}

export function Icon(props: IconProps): JSX.Element {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 24 24"
      width={props.size}
      height={props.size}
      fill="none"
      stroke="currentColor"
      stroke-width={props.strokeWidth ?? 1.75}
      stroke-linecap="round"
      stroke-linejoin="round"
      style={{
        width: `${props.size / 16}rem`,
        height: `${props.size / 16}rem`,
      }}
      class={['inline-block shrink-0', props.class]}
      aria-hidden="true"
    >
      <For each={SHAPES[props.name]}>{(shape) => renderShape(shape)}</For>
    </svg>
  );
}
