export const must = <T extends Element>(
  root: ParentNode,
  selector: string
): T => {
  const found = root.querySelector<T>(selector);
  if (found === null) throw new Error(`missing ${selector}`);

  return found;
};

export const button = (
  name: string,
  root: ParentNode = document
): HTMLButtonElement => {
  const found = [...root.querySelectorAll('button')].find(
    (item) =>
      item.textContent?.trim() === name ||
      item.getAttribute('aria-label') === name
  );
  if (!found) throw new Error(`Missing button ${name}`);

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
