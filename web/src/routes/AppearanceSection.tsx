import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import {
  type Choice,
  choiceLabel,
  FONT_FAMILY_CHOICE,
  FONT_SIZE_CHOICE,
  LINE_HEIGHT_CHOICE,
  LINE_WIDTH_CHOICE,
  THEME_CHOICE,
} from '../components/appearanceChoices';
import {
  FONT_FAMILIES,
  FONT_SIZES,
  LINE_HEIGHTS,
} from '../components/articleTypography';
import { type Locale, locale, setLocale, t } from '../i18n';
import {
  isDefaultAppearance,
  readerAppearance,
  readerTheme,
  resetReaderAppearance,
} from '../state';
import { Button, SegmentedControl, SettingsGroup, SettingsRow } from '../ui';

function ChoiceRow(props: { choice: Choice }): JSX.Element {
  return (
    <SettingsRow label={t(props.choice.labelKey)}>
      <SegmentedControl
        label={t(props.choice.labelKey)}
        values={props.choice.options.map((option) => option.value)}
        value={props.choice.current()}
        labelOf={(value) => choiceLabel(props.choice, value)}
        onChange={props.choice.select}
      />
    </SettingsRow>
  );
}

/** Each language is named in itself, independent of the interface language. */
const LANGUAGE_NAMES: Record<Locale, string> = {
  'zh-CN': '中文',
  en: 'English',
};

const LOCALES: ReadonlyArray<Locale> = ['zh-CN', 'en'];

function TypographyPreview(): JSX.Element {
  return (
    <p
      class="my-4 rounded-box bg-base-200 px-5 py-4"
      style={{
        'font-family': FONT_FAMILIES[readerAppearance().fontFamily],
        'font-size': FONT_SIZES[readerAppearance().fontSize],
        'line-height': LINE_HEIGHTS[readerAppearance().lineHeight],
      }}
    >
      {t('settings.appearancePreview')}
    </p>
  );
}

/** `RD-APPEAR-1`, `CM-I18N-1`: device-local preferences that apply without saving. */
export function AppearanceSection(): JSX.Element {
  return (
    <>
      <SettingsGroup title={t('settings.interfaceHeading')}>
        <ChoiceRow choice={THEME_CHOICE} />
        <SettingsRow label={t('settings.languageLabel')}>
          <SegmentedControl
            label={t('settings.languageLabel')}
            values={LOCALES}
            value={locale()}
            labelOf={(value) => LANGUAGE_NAMES[value as Locale]}
            onChange={(value) => setLocale(value as Locale)}
          />
        </SettingsRow>
      </SettingsGroup>
      <SettingsGroup
        title={t('settings.readingHeading')}
        footer={
          <Show when={!isDefaultAppearance() || readerTheme() !== 'auto'}>
            <Button
              size="sm"
              onClick={(event) => {
                const group = event.currentTarget.closest('section');
                resetReaderAppearance();
                group
                  ?.querySelector<HTMLInputElement>('input:checked')
                  ?.focus();
              }}
            >
              {t('reader.resetAppearance')}
            </Button>
          </Show>
        }
      >
        <TypographyPreview />
        <ChoiceRow choice={FONT_FAMILY_CHOICE} />
        <ChoiceRow choice={FONT_SIZE_CHOICE} />
        <ChoiceRow choice={LINE_HEIGHT_CHOICE} />
        <ChoiceRow choice={LINE_WIDTH_CHOICE} />
      </SettingsGroup>
    </>
  );
}
