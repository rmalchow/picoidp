import { inject } from '@angular/core';
import { CanActivateFn, Router, Routes } from '@angular/router';
import { Overview } from './tools/overview';
import { ToolsApi } from './tools/tools-api';
import { holdsWholeDirectory, writesRootFolder } from './tools/rules';

/** The roots of the caller's session, as GET /api/session gives them. */
type Roots = Awaited<ReturnType<ToolsApi['session']>>['roots'];

/** Admits a caller whose session roots satisfy the rule; anyone else goes to the overview. */
function rootGuard(rule: (roots: Roots) => boolean): CanActivateFn {
  return async () => {
    const api = inject(ToolsApi);
    const router = inject(Router);
    const s = await api.session().catch(() => null);
    return (s && rule(s.roots)) || router.createUrlTree(['/']);
  };
}

/** The audit log and statistics: admin on the root folder. */
const wholeLog = rootGuard(holdsWholeDirectory);
/** Settings: write on the root folder. */
const writesRoot = rootGuard(writesRootFolder);

export const routes: Routes = [
  { path: '', pathMatch: 'full', title: 'Overview · PicoIDP', component: Overview },
  { path: 'approvals', title: 'Approvals · PicoIDP', loadComponent: () => import('./tools/approvals').then((m) => m.Approvals) },
  { path: 'search', title: 'Search · PicoIDP', loadComponent: () => import('./tools/search').then((m) => m.Search) },
  { path: 'audit', title: 'Audit log · PicoIDP', canActivate: [wholeLog], loadComponent: () => import('./tools/audit-page').then((m) => m.AuditPage) },
  { path: 'statistics', title: 'Statistics · PicoIDP', canActivate: [wholeLog], loadComponent: () => import('./tools/stats-page').then((m) => m.StatsPage) },
  { path: 'settings', pathMatch: 'full', redirectTo: 'settings/sign-in' },
  { path: 'settings/:tab', title: 'Settings · PicoIDP', canActivate: [writesRoot], loadComponent: () => import('./tools/settings-page').then((m) => m.SettingsPage) },
  { path: 'users', title: 'Users · PicoIDP', loadComponent: () => import('./objects/object-list').then((m) => m.ObjectList), data: { kind: 'user' } },
  { path: 'users/new', title: 'New user · PicoIDP', loadComponent: () => import('./objects/create-page').then((m) => m.CreatePage), data: { kind: 'user' } },
  { path: 'groups', title: 'Groups · PicoIDP', loadComponent: () => import('./objects/object-list').then((m) => m.ObjectList), data: { kind: 'group' } },
  { path: 'groups/new', title: 'New group · PicoIDP', loadComponent: () => import('./objects/create-page').then((m) => m.CreatePage), data: { kind: 'group' } },
  { path: 'clients', title: 'Clients · PicoIDP', loadComponent: () => import('./objects/object-list').then((m) => m.ObjectList), data: { kind: 'client' } },
  { path: 'clients/new', title: 'New client · PicoIDP', loadComponent: () => import('./objects/create-page').then((m) => m.CreatePage), data: { kind: 'client' } },
  { path: 'folders', title: 'Folders · PicoIDP', loadComponent: () => import('./objects/object-list').then((m) => m.ObjectList), data: { kind: 'folder' } },
  { path: 'folders/new', title: 'New folder · PicoIDP', loadComponent: () => import('./objects/create-page').then((m) => m.CreatePage), data: { kind: 'folder' } },
  { path: 'objects/:id', pathMatch: 'full', redirectTo: 'objects/:id/attributes' },
  { path: 'objects/:id/:tab', title: 'Object · PicoIDP', loadComponent: () => import('./objects/object-pane').then((m) => m.ObjectPane) },
  { path: '**', redirectTo: '' },
];
