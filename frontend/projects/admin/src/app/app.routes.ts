import { inject } from '@angular/core';
import { type CanActivateFn, Router, type Routes } from '@angular/router';
import { AdminApi } from './admin-api';
import { holdsWholeDirectory } from './rules';

/** /audit: only for whoever holds admin on the root folder (the sidebar offers it only then); others go to the Overview. */
const wholeLog: CanActivateFn = async () => {
  const api = inject(AdminApi);
  const router = inject(Router);
  const s = api.session() ?? (await api.loadSession().catch(() => null));
  return holdsWholeDirectory(s?.roots ?? []) || router.createUrlTree(['/']);
};

// design Decision 1; every view is its own lazy chunk.
const list = () => import('./object-list').then((m) => m.ObjectList);
const create = () => import('./create-page').then((m) => m.CreatePage);
export const routes: Routes = [
  { path: '', pathMatch: 'full', title: 'Overview · Administration', loadComponent: () => import('./overview').then((m) => m.Overview) },
  { path: 'users', title: 'Users · Administration', loadComponent: list, data: { kind: 'user' } },
  { path: 'users/new', title: 'New users · Administration', loadComponent: create, data: { kind: 'user' } },
  { path: 'groups', title: 'Groups · Administration', loadComponent: list, data: { kind: 'group' } },
  { path: 'groups/new', title: 'New groups · Administration', loadComponent: create, data: { kind: 'group' } },
  { path: 'clients', title: 'Clients · Administration', loadComponent: list, data: { kind: 'client' } },
  { path: 'clients/new', title: 'New clients · Administration', loadComponent: create, data: { kind: 'client' } },
  { path: 'folders', title: 'Folders · Administration', loadComponent: list, data: { kind: 'folder' } },
  { path: 'folders/new', title: 'New folders · Administration', loadComponent: create, data: { kind: 'folder' } },
  { path: 'objects/:id', pathMatch: 'full', redirectTo: 'objects/:id/attributes' },
  { path: 'objects/:id/:tab', title: 'Administration', loadComponent: () => import('./object-pane').then((m) => m.ObjectPane) },
  { path: 'search', title: 'Search · Administration', loadComponent: () => import('./search').then((m) => m.Search) },
  { path: 'audit', title: 'Audit log · Administration', canActivate: [wholeLog], loadComponent: () => import('./audit-page').then((m) => m.AuditPage) },
  { path: '**', redirectTo: '' },
];
