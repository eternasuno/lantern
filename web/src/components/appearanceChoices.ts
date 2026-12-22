import { type Dict, t } from '../i18n';
import {
  type ReaderAppearance,
  type ReaderTheme,
  readerAppearance,
  readerTheme,
  setReaderTheme,
  updateReaderAppearance,
} from '../state';

type LabelKey = `reader.${keyof Dict['reader'] & string}`;

interface ChoiceOption<T extends string> {
  value: T;
  labelKey: LabelKey;
}

/** `RD-APPEAR-1`: one tiered picker, shown in the view options menu and in settings. */
export interface Choice {
  labelKey: LabelKey;
  options: ReadonlyArray<ChoiceOption<string>>;
  current: () => string;
  select: (value: string) => void;
}

const appearanceChoice = <K extends keyof ReaderAppearance>(
  key: K,
  labelKey: LabelKey,
  options: ReadonlyArray<ChoiceOption<ReaderAppearance[K]>>
): Choice => ({
  labelKey,
  options,
  current: () => readerAppearance()[key],
  // `select` only receives values from `options`, which are typed above.
  select: (value) =>
    updateReaderAppearance({ [key]: value } as Partial<ReaderAppearance>),
});

const THEME_OPTIONS: ReadonlyArray<ChoiceOption<ReaderTheme>> = [
  { value: 'auto', labelKey: 'reader.themeAuto' },
  { value: 'light', labelKey: 'reader.themeLight' },
  { value: 'dark', labelKey: 'reader.themeDark' },
];

export const THEME_CHOICE: Choice = {
  labelKey: 'reader.theme',
  options: THEME_OPTIONS,
  current: readerTheme,
  select: (value) => setReaderTheme(value as ReaderTheme),
};

export const FONT_FAMILY_CHOICE = appearanceChoice(
  'fontFamily',
  'reader.fontFamily',
  [
    { value: 'sans', labelKey: 'reader.fontSans' },
    { value: 'serif', labelKey: 'reader.fontSerif' },
  ]
);

export const FONT_SIZE_CHOICE = appearanceChoice(
  'fontSize',
  'reader.fontSize',
  [
    { value: 'sm', labelKey: 'reader.fontSizeSm' },
    { value: 'md', labelKey: 'reader.fontSizeMd' },
    { value: 'lg', labelKey: 'reader.fontSizeLg' },
    { value: 'xl', labelKey: 'reader.fontSizeXl' },
  ]
);

export const LINE_HEIGHT_CHOICE = appearanceChoice(
  'lineHeight',
  'reader.lineHeight',
  [
    { value: 'compact', labelKey: 'reader.lineHeightCompact' },
    { value: 'medium', labelKey: 'reader.lineHeightMedium' },
    { value: 'relaxed', labelKey: 'reader.lineHeightRelaxed' },
  ]
);

export const LINE_WIDTH_CHOICE = appearanceChoice(
  'lineWidth',
  'reader.lineWidth',
  [
    { value: 'narrow', labelKey: 'reader.lineWidthNarrow' },
    { value: 'medium', labelKey: 'reader.lineWidthMedium' },
    { value: 'wide', labelKey: 'reader.lineWidthWide' },
  ]
);

export const choiceLabel = (choice: Choice, value: string): string =>
  t(
    choice.options.find((option) => option.value === value)?.labelKey ??
      choice.labelKey
  );
