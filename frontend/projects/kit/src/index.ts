// The shared UI kit of the idp's web apps, trimmed from katalog's. Source, not a library: each app
// compiles it through the @idp/kit path alias; the styles come in through the includePaths.
export { Icon } from './icon';
export { ICONS, type IconName } from './icons';
export { Theme, type ThemeMode } from './theme';
export { Avatar, initials } from './avatar';
export { AppLogo } from './app-logo';
export { AppTiles, type LaunchApp } from './app-tiles';
export { Footer } from './footer';
export { GO_TO, unauthorized, apiError, type ApiError } from './http';
export { Toggle } from './toggle';
export { TopBar } from './top-bar';
export { UserMenu, type TopBarUser } from './user-menu';
export { SearchKey, isSearchKey, AppFilter, filterApps, APP_FILTER_ABOVE } from './search-key';
