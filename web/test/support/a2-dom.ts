export const must = <T extends Element>(
  root: ParentNode,
  selector: string
): T => {
  const found = root.querySelector<T>(selector);
  if (found === null) throw new Error(`missing ${selector}`);

  return found;
};

export const findButton = (
  root: ParentNode,
  text: string
): HTMLButtonElement => {
  const found = Array.from(root.querySelectorAll('button')).find((element) =>
    element.textContent?.includes(text)
  );
  if (found === undefined) throw new Error(`missing button ${text}`);

  return found;
};

export const typeInto = (
  root: ParentNode,
  selector: string,
  value: string
): void => {
  const input = must<HTMLInputElement>(root, selector);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
};
