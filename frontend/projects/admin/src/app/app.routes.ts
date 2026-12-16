import { inject } from '@angular/core';
import { type CanActivateFn, Router, type Routes } from '@angular/router';
import { AdminApi, type Session } from './admin-api';
import { t } from './i18n';
import { holdsWholeDirectory, writesRootFolder } from './rules';

/** A guard admitting a caller whose session roots satisfy rule; others go to the Overview. */
export function rootGuard(rule: (roots: Session['roots']) => boolean): CanActivateFn {
  return async () => {
    const api = inject(AdminApi);
    const router = inject(Router);
    const s = api.session() ?? (await api.loadSession().catch(() => null));
    return rule(s?.roots ?? []) || router.createUrlTree(['/']);
  };
}

/** /audit and /statistics: only for whoever holds admin on the root folder (the sidebar and the Overview offer them only then). */
const wholeLog = rootGuard(holdsWholeDirectory);
/** /settings: only for whoever holds write on the root folder (admin-theming-ui design Decision 2). */
const writesRoot = rootGuard(writesRootFolder);

// design Decision 1; every view is its own lazy chunk.
const list = () => import('./object-list').then((m) => m.ObjectList);
const create = () => import('./create-page').then((m) => m.CreatePage);
export const routes: Routes = [
  { path: '', pathMatch: 'full', title: () => t('admin.shell.title_overview'), loadComponent: () => import('./overview').then((m) => m.Overview) },
  { path: 'approvals', title: () => t('admin.shell.title_approvals'), loadComponent: () => import('./approvals').then((m) => m.Approvals) },
  { path: 'users', title: () => t('admin.shell.title_users'), loadComponent: list, data: { kind: 'user' } },
  { path: 'users/new', title: () => t('admin.shell.title_new_user'), loadComponent: create, data: { kind: 'user' } },
  { path: 'groups', title: () => t('admin.shell.title_groups'), loadComponent: list, data: { kind: 'group' } },
  { path: 'groups/new', title: () => t('admin.shell.title_new_group'), loadComponent: create, data: { kind: 'group' } },
  { path: 'clients', title: () => t('admin.shell.title_clients'), loadComponent: list, data: { kind: 'client' } },
  { path: 'clients/new', title: () => t('admin.shell.title_new_client'), loadComponent: create, data: { kind: 'client' } },
  { path: 'folders', title: () => t('admin.shell.title_folders'), loadComponent: list, data: { kind: 'folder' } },
  { path: 'folders/new', title: () => t('admin.shell.title_new_folder'), loadComponent: create, data: { kind: 'folder' } },
  { path: 'objects/:id', pathMatch: 'full', redirectTo: 'objects/:id/attributes' },
  { path: 'objects/:id/:tab', title: () => t('admin.shell.administration'), loadComponent: () => import('./object-pane').then((m) => m.ObjectPane) },
  { path: 'search', title: () => t('admin.shell.title_search'), loadComponent: () => import('./search').then((m) => m.Search) },
  { path: 'audit', title: () => t('admin.shell.title_audit'), canActivate: [wholeLog], loadComponent: () => import('./audit-page').then((m) => m.AuditPage) },
  { path: 'statistics', title: () => t('admin.shell.title_statistics'), canActivate: [wholeLog], loadComponent: () => import('./stats-page').then((m) => m.StatsPage) },
  { path: 'settings', pathMatch: 'full', redirectTo: 'settings/sign-in' },
  { path: 'settings/:tab', title: () => t('admin.shell.title_settings'), canActivate: [writesRoot], loadComponent: () => import('./settings-page').then((m) => m.SettingsPage) },
  { path: '**', redirectTo: '' },
];
