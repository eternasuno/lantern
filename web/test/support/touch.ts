export const touch = (clientX: number, clientY: number): Touch =>
  ({ clientX, clientY }) as Touch;

export const dispatchTouch = (
  target: HTMLElement,
  type: 'touchstart' | 'touchmove' | 'touchend',
  point: Touch,
  extraTouch?: Touch,
  cancelable = true
): TouchEvent => {
  const activeTouches = extraTouch ? [point, extraTouch] : [point];
  const event = new TouchEvent(type, {
    bubbles: true,
    cancelable,
    touches: type === 'touchend' ? [] : activeTouches,
    changedTouches: [point],
  });
  target.dispatchEvent(event);

  return event;
};
