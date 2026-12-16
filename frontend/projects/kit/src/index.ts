// The shared UI kit of the idp's web apps, trimmed from katalog's. Source, not a library: each app
// compiles it through the @idp/kit path alias; the styles come in through the kit stylesheet entries.
export { Icon } from './icon';
export type { IconName } from './icons';
export { Theme } from './theme';
export { Avatar } from './avatar';
export { AppLogo } from './app-logo';
export { Brand, BrandLockup, BrandMark, type ThemeBrand } from './brand-mark';
export { AppTiles, type Application } from './app-tiles';
export { Digits } from './digits';
export { Dismiss } from './dismiss';
export { Footer } from './footer';
export { GO_TO, unauthorized, apiError, type ApiError } from './http';
export { Toggle } from './toggle';
export {
  LANGUAGES, type Lang, type Entry, type Translation, type Catalogs, type Params, type DateStyle,
  language, useLanguage, followLanguage, translator, pluralOf, formatNumber, formatDate, listOf, aroundLink, When,
} from './i18n';
export { LangMenu } from './lang-menu';
export { TopBar } from './top-bar';
export { UserMenu } from './user-menu';
export { SearchKey } from './search-key';
export { Paging, PAGE_SIZE, PAGE_SIZES, type Fetch, type Page } from './paging';
export { Pager } from './pager';
export { debounced } from './debounce';
export { SHARED_UI_VERSION } from '@shared-ui';
