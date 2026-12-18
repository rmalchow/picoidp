// The shared UI kit of the idp's web apps, trimmed from katalog's. Source, not a library: each app
// compiles it through the @idp/shared path alias; the styles come in through the kit stylesheet entries.
export { GO_TO, unauthorized, apiError, type ApiError } from './http';
export { kt } from './messages';
export {
  LANGUAGES, type Lang, type Entry, type Translation, type Catalogs, type Params, type DateStyle,
  language, useLanguage, followLanguage, translator, pluralOf, formatNumber, formatDate, listOf, aroundLink, When,
} from './i18n';
export { LangMenu } from './lang-menu';
export { AppFilter } from './app-filter';
export { IdpBrandMark } from './idp-logo';
import { BUILTIN_BRAND } from '@shared-ui';
import { IdpBrandMark } from './idp-logo';

/** picoidp's built-in logo for the shared kit's brand: the apps provide it as BUILTIN_BRAND. */
export const IDP_BUILTIN_BRAND = { provide: BUILTIN_BRAND, useValue: { mark: IdpBrandMark } };
export { kitPagerTexts } from './pager';
export {
  SHARED_UI_VERSION, AppLogo, AppTiles, APP_FILTER_ABOVE, Avatar, Brand, BrandMark, BUILTIN_BRAND, Footer, TopBar, UserMenu, filterApps,
  Paging, PAGE_SIZE, PAGE_SIZES, type Fetch, type Page, Combobox, ComboboxOption, Pager, KIT_PAGER_TEXTS, type PagerTexts,
  type Application, type ThemeBrand, type TopBarUser,
  Icon, type IconName, PageHead, Dismiss, Toggle, ColumnHead, Digits, Theme, THEME_KEY, debounced, SearchKey, isSearchKey, Confirm, Notice, type Tone, showDialog,
} from '@shared-ui';

/** The product's name and repository: the shared shell takes them as inputs, the apps pass these. */
export const PRODUCT = { name: 'PicoIDP', repo: 'https://github.com/rmalchow/picoidp' } as const;
