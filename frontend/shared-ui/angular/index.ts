// The shared Angular parts (openspec shared-ui-foundation). Generic only: nothing here names an app route,
// role or text. The boundary check (frontend/scripts/check-shared-ui.mjs) enforces that.

/** The version of the shared UI this build contains. Bumped by hand when frontend/shared-ui/ changes in a way an app must follow. */
export const SHARED_UI_VERSION = '0.1.0';

export { AppTiles, APP_FILTER_ABOVE, filterApps, type Application } from './app-tiles';
export { AppLogo } from './app-logo';
export { Brand, BrandMark, BUILTIN_BRAND, type ThemeBrand } from './brand-mark';
export { Footer } from './footer';
export { TopBar } from './top-bar';
export { Avatar } from './avatar';
export { menuKey } from './menu-keys';
export { LangMenu as KitLangMenu, type LangOption } from './lang-menu';
export { UserMenu, type TopBarUser } from './user-menu';
export { PageHead } from './page-head';
export { Combobox, ComboboxOption } from './combobox';
export { Pager } from './pager';
export { KIT_PAGER_TEXTS, type PagerTexts } from './pager-texts';
export { Paging, PAGE_SIZE, PAGE_SIZES, type Fetch, type Page } from './paging';
export { Icon } from './icon';
export type { IconName } from './icons';
export { Dismiss } from './dismiss';
export { debounced } from './debounce';
export { Toggle } from './toggle';
export { ColumnHead } from './column-head';
export { Digits } from './digits';
export { Theme, THEME_KEY } from './theme';
export { SearchKey, isSearchKey } from './search-key';
export { Confirm } from './confirm';
export { Notice, type Tone } from './notice';
export { showDialog } from './dialog';
