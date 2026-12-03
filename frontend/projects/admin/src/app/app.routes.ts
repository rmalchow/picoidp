import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { type CanActivateFn, Router, type Routes } from '@angular/router';
import { AdminApi } from './admin-api';
import { holdsWholeDirectory } from './rules';

/** /folders: the caller's first folder root, else the folder above the first root; none: say so. */
const firstFolder: CanActivateFn = async () => {
  const api = inject(AdminApi);
  const router = inject(Router);
  const s = api.session() ?? (await api.loadSession().catch(() => null));
  const roots = s?.roots ?? [];
  const id = roots.find((r) => r.kind === 'folder')?.id ?? roots[0]?.path?.at(-1)?.id;
  return id ? router.createUrlTree(['/objects', id, 'attributes']) : true;
};

/** /audit: only for whoever holds admin on the root folder (the sidebar offers it only then); others go to the Overview. */
const wholeLog: CanActivateFn = async () => {
  const api = inject(AdminApi);
  const router = inject(Router);
  const s = api.session() ?? (await api.loadSession().catch(() => null));
  return holdsWholeDirectory(s?.roots ?? []) || router.createUrlTree(['/']);
};

@Component({
  selector: 'idp-no-folders',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<div class="card empty"><p>You cannot browse any folder.</p></div>`,
})
class NoFolders {}

// design Decision 1; every view is its own lazy chunk.
const list = () => import('./object-list').then((m) => m.ObjectList);
export const routes: Routes = [
  { path: '', pathMatch: 'full', title: 'Overview · Administration', loadComponent: () => import('./overview').then((m) => m.Overview) },
  { path: 'users', title: 'Users · Administration', loadComponent: list, data: { kind: 'user' } },
  { path: 'groups', title: 'Groups · Administration', loadComponent: list, data: { kind: 'group' } },
  { path: 'clients', title: 'Clients · Administration', loadComponent: list, data: { kind: 'client' } },
  { path: 'folders', title: 'Folders · Administration', canActivate: [firstFolder], component: NoFolders },
  { path: 'objects/:id', pathMatch: 'full', redirectTo: 'objects/:id/attributes' },
  { path: 'objects/:id/new/:kind', title: 'New · Administration', loadComponent: () => import('./create').then((m) => m.Create) },
  { path: 'objects/:id/:tab', title: 'Administration', loadComponent: () => import('./object-pane').then((m) => m.ObjectPane) },
  { path: 'search', title: 'Search · Administration', loadComponent: () => import('./search').then((m) => m.Search) },
  { path: 'audit', title: 'Audit log · Administration', canActivate: [wholeLog], loadComponent: () => import('./audit-page').then((m) => m.AuditPage) },
  { path: '**', redirectTo: '' },
];
