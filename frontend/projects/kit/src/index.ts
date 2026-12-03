// The shared UI kit of the idp's web apps, trimmed from katalog's. Source, not a library: each app
// compiles it through the @idp/kit path alias; the styles come in through the includePaths.
export { Icon } from './icon';
export { ICONS, type IconName } from './icons';
export { Theme, type ThemeChoice } from './theme';
export { ThemeButton } from './theme-button';
export { Avatar, initials } from './avatar';
export { GO_TO, unauthorized, apiError, type ApiError } from './http';
export { TopBar, type TopBarUser } from './top-bar';
