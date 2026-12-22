import type { JSX } from '@solidjs/web';
import { For } from 'solid-js';
import type { Feed, ReaderMode } from '../api';
import { t } from '../i18n';
import { changeFeedReaderMode } from '../state';
import { MenuDivider, MenuRadio } from '../ui';
import { BackHeader } from './BackHeader';

const READER_MODES: ReadonlyArray<{
  mode: ReaderMode;
  label: 'feeds.modeDefault' | 'feeds.modeExtracted';
}> = [
  { mode: 'default', label: 'feeds.modeDefault' },
  { mode: 'extracted', label: 'feeds.modeExtracted' },
];

/**
 * `FD-PREF-1` / `RD-MODE-1`: in-menu picker for a feed's stored starting view. The
 * embedded webpage view is not offered here; it is only a temporary reader toggle.
 */
export function FeedReaderModeSubpanel(props: {
  feed: Feed;
  onBack: () => void;
}): JSX.Element {
  return (
    <>
      <BackHeader label={t('feeds.defaultDisplay')} onBack={props.onBack} />
      <MenuDivider />
      <For each={READER_MODES}>
        {(option) => (
          <MenuRadio
            checked={props.feed.readerMode === option.mode}
            onSelect={() => {
              if (props.feed.readerMode !== option.mode) {
                void changeFeedReaderMode(props.feed.id, option.mode);
              }
            }}
          >
            {t(option.label)}
          </MenuRadio>
        )}
      </For>
    </>
  );
}
