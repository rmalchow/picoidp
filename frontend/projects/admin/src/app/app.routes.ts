import { inject } from '@angular/core';
import { type CanActivateFn, Router, type Routes } from '@angular/router';
import { AdminApi, type Session } from './admin-api';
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
  { path: '', pathMatch: 'full', title: 'Overview · Administration', loadComponent: () => import('./overview').then((m) => m.Overview) },
  { path: 'approvals', title: 'Pending approvals · Administration', loadComponent: () => import('./approvals').then((m) => m.Approvals) },
  { path: 'users', title: 'Users · Administration', loadComponent: list, data: { kind: 'user' } },
  { path: 'users/new', title: 'New user · Administration', loadComponent: create, data: { kind: 'user' } },
  { path: 'groups', title: 'Groups · Administration', loadComponent: list, data: { kind: 'group' } },
  { path: 'groups/new', title: 'New group · Administration', loadComponent: create, data: { kind: 'group' } },
  { path: 'clients', title: 'Clients · Administration', loadComponent: list, data: { kind: 'client' } },
  { path: 'clients/new', title: 'New client · Administration', loadComponent: create, data: { kind: 'client' } },
  { path: 'folders', title: 'Folders · Administration', loadComponent: list, data: { kind: 'folder' } },
  { path: 'folders/new', title: 'New folder · Administration', loadComponent: create, data: { kind: 'folder' } },
  { path: 'objects/:id', pathMatch: 'full', redirectTo: 'objects/:id/attributes' },
  { path: 'objects/:id/:tab', title: 'Administration', loadComponent: () => import('./object-pane').then((m) => m.ObjectPane) },
  { path: 'search', title: 'Search · Administration', loadComponent: () => import('./search').then((m) => m.Search) },
  { path: 'audit', title: 'Audit log · Administration', canActivate: [wholeLog], loadComponent: () => import('./audit-page').then((m) => m.AuditPage) },
  { path: 'statistics', title: 'Sign-in statistics · Administration', canActivate: [wholeLog], loadComponent: () => import('./stats-page').then((m) => m.StatsPage) },
  { path: 'settings', pathMatch: 'full', redirectTo: 'settings/sign-in' },
  { path: 'settings/:tab', title: 'Settings · Administration', canActivate: [writesRoot], loadComponent: () => import('./settings-page').then((m) => m.SettingsPage) },
  { path: '**', redirectTo: '' },
];
