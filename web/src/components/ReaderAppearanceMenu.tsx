import type { JSX } from '@solidjs/web';
import { createSignal, For, Show } from 'solid-js';
import { t } from '../i18n';
import {
  isDefaultAppearance,
  readerTheme,
  resetReaderAppearance,
} from '../state';
import { Icon, MenuDivider, MenuItem, MenuRadio } from '../ui';
import {
  type Choice,
  choiceLabel,
  FONT_FAMILY_CHOICE,
  FONT_SIZE_CHOICE,
  LINE_HEIGHT_CHOICE,
  LINE_WIDTH_CHOICE,
  THEME_CHOICE,
} from './appearanceChoices';
import { BackHeader, MENU_ROW_CLASSES } from './BackHeader';

const ChoiceSubpage = (props: {
  choice: Choice;
  onBack: () => void;
}): JSX.Element => (
  <>
    <BackHeader label={t(props.choice.labelKey)} onBack={props.onBack} />
    <div data-keep-open="true">
      <For each={props.choice.options}>
        {(opt) => (
          <MenuRadio
            checked={props.choice.current() === opt.value}
            onSelect={() => props.choice.select(opt.value)}
          >
            {t(opt.labelKey)}
          </MenuRadio>
        )}
      </For>
    </div>
  </>
);

const ChoiceRow = (props: {
  choice: Choice;
  onOpen: () => void;
}): JSX.Element => (
  <button
    type="button"
    role="menuitem"
    data-keep-open="true"
    class={MENU_ROW_CLASSES}
    onClick={props.onOpen}
  >
    <span class="flex-1 truncate">{t(props.choice.labelKey)}</span>
    <span class="text-sm text-base-content/70">
      {choiceLabel(props.choice, props.choice.current())}
    </span>
    <span class="flex size-4 shrink-0 items-center justify-center opacity-50">
      <Icon name="chevron-right" size={16} />
    </span>
  </button>
);

const RootViewOptions = (props: {
  onBack: () => void;
  onOpen: (choice: Choice) => void;
}): JSX.Element => (
  <>
    <BackHeader label={t('reader.appearance')} onBack={props.onBack} />
    <ChoiceRow
      choice={THEME_CHOICE}
      onOpen={() => props.onOpen(THEME_CHOICE)}
    />
    <MenuDivider />
    <ChoiceRow
      choice={FONT_FAMILY_CHOICE}
      onOpen={() => props.onOpen(FONT_FAMILY_CHOICE)}
    />
    <ChoiceRow
      choice={FONT_SIZE_CHOICE}
      onOpen={() => props.onOpen(FONT_SIZE_CHOICE)}
    />
    <ChoiceRow
      choice={LINE_HEIGHT_CHOICE}
      onOpen={() => props.onOpen(LINE_HEIGHT_CHOICE)}
    />
    <ChoiceRow
      choice={LINE_WIDTH_CHOICE}
      onOpen={() => props.onOpen(LINE_WIDTH_CHOICE)}
    />
    <Show when={!isDefaultAppearance() || readerTheme() !== 'auto'}>
      <MenuDivider />
      <MenuItem keepOpen onSelect={() => resetReaderAppearance()}>
        {t('reader.resetAppearance')}
      </MenuItem>
    </Show>
  </>
);

/**
 * `RD-APPEAR-1`: in-menu view options panel (theme, font, and tiered font size,
 * line height, and content width pickers), shared by the reader and sidebar menus.
 */
export function ReaderViewOptionsPanel(props: {
  onBack: () => void;
}): JSX.Element {
  const [subpage, setSubpage] = createSignal<Choice | null>(null);

  return (
    <div class="min-w-60">
      <Show
        when={subpage()}
        fallback={<RootViewOptions onBack={props.onBack} onOpen={setSubpage} />}
      >
        {(choice) => (
          <ChoiceSubpage choice={choice()} onBack={() => setSubpage(null)} />
        )}
      </Show>
    </div>
  );
}
