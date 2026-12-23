import { useBeforeLeave, useNavigate } from '@solidjs/router';
import type { JSX } from '@solidjs/web';
import type { StoreSetter } from 'solid-js';
import {
  createSignal,
  createStore,
  For,
  onSettled,
  Show,
  untrack,
} from 'solid-js';
import { t } from '../i18n';
import type { SettingsDrafts, SettingsSection } from '../state';
import {
  draftsFromSettings,
  errorText,
  HOME_PATH,
  hasAnyUnsavedChanges,
  isSaving,
  isSectionDirty,
  loadApiTokens,
  loadSettings,
  refreshKindleSends,
  settings,
} from '../state';
import { Button, Icon, type IconName, SHEET_CLASSES, showToast } from '../ui';
import { ApiTokensSection } from './ApiTokensSection';
import { AppearanceSection } from './AppearanceSection';
import { KindleSection } from './KindleSections';
import { ServicesSection } from './ServicesSection';
import { ArticlesSection } from './SettingsSections';
import type { SettingsDraftProps } from './settingsHelpers';

/** Shared with `SettingsSkeleton` so the placeholder and the page line up. */
export const SETTINGS_SHELL_CLASSES =
  'flex h-dvh flex-col overflow-hidden bg-base-200 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] md:grid md:grid-cols-[15rem_minmax(0,1fr)] md:grid-rows-[minmax(0,1fr)]';
export const SETTINGS_SHEET_FRAME_CLASSES =
  'flex min-h-0 flex-1 md:p-2 md:pl-0';
export const SETTINGS_CONTENT_CLASSES =
  'mx-auto max-w-3xl px-4 py-6 sm:px-8 md:py-10';

const SECTIONS = [
  {
    id: 'appearance',
    labelKey: 'settings.sectionAppearance',
    introKey: 'settings.appearanceIntro',
    icon: 'typography',
  },
  {
    id: 'articles',
    labelKey: 'settings.sectionArticles',
    introKey: 'settings.articlesIntro',
    icon: 'layers',
  },
  {
    id: 'kindle',
    labelKey: 'settings.sectionKindle',
    introKey: 'settings.kindleIntro',
    icon: 'book',
  },
  {
    id: 'services',
    labelKey: 'settings.sectionServices',
    introKey: 'settings.servicesIntro',
    icon: 'globe',
  },
  {
    id: 'api',
    labelKey: 'settings.sectionApi',
    introKey: 'settings.apiIntro',
    icon: 'key',
  },
] as const satisfies ReadonlyArray<{
  id: SettingsSection;
  labelKey: Parameters<typeof t>[0];
  introKey: Parameters<typeof t>[0];
  icon: IconName;
}>;

const SECTION_LOADERS: Partial<
  Record<SettingsSection, () => Promise<unknown>>
> = {
  kindle: refreshKindleSends,
  api: loadApiTokens,
};

function SettingsHeader(props: { onLeave: () => void }): JSX.Element {
  return (
    <header class="flex min-h-13 items-center gap-1 md:flex-col md:items-start md:gap-4 md:pb-3">
      <Button
        size="sm"
        class="px-2 font-medium max-md:size-10 md:mt-2"
        aria-label={t('settings.backToLibrary')}
        title={t('settings.backToLibrary')}
        disabled={isSaving()}
        onClick={props.onLeave}
      >
        <Icon name="arrow-left" size={18} />
        <span class="max-md:hidden">{t('settings.backToLibrary')}</span>
      </Button>
      <h1 class="text-lg font-semibold md:px-2 md:text-xl">
        {t('settings.title')}
      </h1>
    </header>
  );
}

interface SettingsNavProps {
  active: SettingsSection;
  drafts: SettingsDrafts;
  onSelect: (section: SettingsSection) => void;
}

function SettingsNav(props: SettingsNavProps): JSX.Element {
  return (
    <nav
      class="flex gap-1 max-md:-mx-3 max-md:overflow-x-auto max-md:px-3 max-md:pb-2 md:flex-col md:gap-0.5"
      aria-label={t('settings.title')}
    >
      <For each={SECTIONS}>
        {(section) => (
          <button
            type="button"
            class={[
              'flex shrink-0 items-center gap-2.5 rounded-field px-3 py-2 text-left text-sm whitespace-nowrap transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary disabled:cursor-not-allowed max-md:min-h-10 md:px-2',
              props.active === section.id
                ? 'bg-base-content/10 font-semibold'
                : 'font-medium text-base-content/80 hover:bg-base-content/5',
            ]}
            aria-current={props.active === section.id ? 'page' : undefined}
            disabled={isSaving()}
            onClick={(event) => {
              event.currentTarget.scrollIntoView?.({
                block: 'nearest',
                inline: 'nearest',
              });
              props.onSelect(section.id);
            }}
          >
            <span
              class={[
                'flex max-md:hidden',
                props.active === section.id ? 'text-primary' : 'opacity-70',
              ]}
            >
              <Icon name={section.icon} size={18} />
            </span>
            <span class="flex-1">{t(section.labelKey)}</span>
            <Show when={isSectionDirty(section.id, props.drafts)}>
              <span class="size-2 rounded-full bg-primary" aria-hidden="true" />
              <span class="sr-only">{t('settings.unsaved')}</span>
            </Show>
          </button>
        )}
      </For>
    </nav>
  );
}

function SettingsPanel(props: {
  id: SettingsSection;
  active: SettingsSection;
  children: JSX.Element;
}): JSX.Element {
  const section = () => SECTIONS.find(({ id }) => id === props.id);

  return (
    <Show when={section()}>
      {(current) => (
        <section
          class={props.active === props.id ? 'block' : 'hidden'}
          aria-label={t(current().labelKey)}
        >
          <h2 class="text-2xl font-semibold tracking-tight">
            {t(current().labelKey)}
          </h2>
          <p class="mt-1.5 text-sm leading-relaxed text-base-content/70">
            {t(current().introKey)}
          </p>
          <div class="mt-8 flex flex-col gap-10">{props.children}</div>
        </section>
      )}
    </Show>
  );
}

/** Settings forms stay mounted so drafts survive section switches. */
function SettingsPanels(
  props: SettingsDraftProps & {
    active: SettingsSection;
    onGoToServices: () => void;
  }
): JSX.Element {
  return (
    <>
      <SettingsPanel id="appearance" active={props.active}>
        <AppearanceSection />
      </SettingsPanel>
      <SettingsPanel id="articles" active={props.active}>
        <ArticlesSection drafts={props.drafts} setDrafts={props.setDrafts} />
      </SettingsPanel>
      <SettingsPanel id="kindle" active={props.active}>
        <KindleSection
          drafts={props.drafts}
          setDrafts={props.setDrafts}
          onGoToServices={props.onGoToServices}
        />
      </SettingsPanel>
      <SettingsPanel id="services" active={props.active}>
        <ServicesSection drafts={props.drafts} setDrafts={props.setDrafts} />
      </SettingsPanel>
      <SettingsPanel id="api" active={props.active}>
        <ApiTokensSection />
      </SettingsPanel>
    </>
  );
}

const useLeaveGuards = (isDirty: () => boolean): void => {
  onSettled(() => {
    const onBeforeUnload = (event: BeforeUnloadEvent): void => {
      if (!isDirty()) return;

      event.preventDefault();
      const unloadEvent = event;
      unloadEvent.returnValue = '';
    };

    window.addEventListener('beforeunload', onBeforeUnload);

    return () => {
      window.removeEventListener('beforeunload', onBeforeUnload);
    };
  });

  useBeforeLeave((event) => {
    if (event.defaultPrevented || !isDirty()) return;

    if (!window.confirm(t('settings.unsavedLeaveConfirm'))) {
      event.preventDefault();
    }
  });
};

const useSettingsLoad = (setDrafts: StoreSetter<SettingsDrafts>): void => {
  onSettled(() => {
    let active = true;
    const load = async (): Promise<void> => {
      try {
        await loadSettings((loaded) => {
          if (active) setDrafts(() => draftsFromSettings(loaded));
        });
      } catch (error) {
        if (active) showToast(errorText(error), 'error');
      }
    };
    void load();

    return () => {
      active = false;
    };
  });
};

/**
 * One page of sections in the library's shell: navigation on the left (a scrolling strip on narrow
 * screens) and the active section on the raised sheet. Drafts are kept until the page is left.
 */
export function SettingsPage(): JSX.Element {
  const navigate = useNavigate();
  let sheet: HTMLElement | undefined;
  const [activeSection, setActiveSection] =
    createSignal<SettingsSection>('appearance');
  const [drafts, setDrafts] = createStore<SettingsDrafts>(
    draftsFromSettings(untrack(settings))
  );

  useLeaveGuards(() => hasAnyUnsavedChanges(drafts));

  useSettingsLoad(setDrafts);

  const selectSection = (next: SettingsSection): void => {
    if (next === activeSection() || isSaving()) return;

    setActiveSection(next);
    if (sheet) sheet.scrollTop = 0;
    void SECTION_LOADERS[next]?.();
  };

  return (
    <div class={SETTINGS_SHELL_CLASSES}>
      <div class="shrink-0 px-3 md:overflow-y-auto">
        <SettingsHeader onLeave={() => navigate(HOME_PATH)} />
        <SettingsNav
          active={activeSection()}
          drafts={drafts}
          onSelect={selectSection}
        />
      </div>
      <div class={SETTINGS_SHEET_FRAME_CLASSES}>
        <main
          ref={(element) => {
            sheet = element;
          }}
          class={[
            SHEET_CLASSES,
            'min-w-0 flex-1 overflow-y-auto overscroll-contain',
          ]}
        >
          <div class={SETTINGS_CONTENT_CLASSES}>
            <SettingsPanels
              active={activeSection()}
              drafts={drafts}
              setDrafts={setDrafts}
              onGoToServices={() => selectSection('services')}
            />
          </div>
        </main>
      </div>
    </div>
  );
}
