import type { Routes } from '@angular/router';

// design Decision 4; every view is its own lazy chunk.
export const routes: Routes = [
  { path: '', pathMatch: 'full', title: 'Administration', loadComponent: () => import('./start').then((m) => m.Start) },
  { path: 'objects/:id', pathMatch: 'full', redirectTo: 'objects/:id/attributes' },
  { path: 'objects/:id/new/:kind', title: 'New', loadComponent: () => import('./create').then((m) => m.Create) },
  { path: 'objects/:id/:tab', title: 'Administration', loadComponent: () => import('./object-pane').then((m) => m.ObjectPane) },
  { path: 'search', title: 'Search', loadComponent: () => import('./search').then((m) => m.Search) },
  { path: 'audit', title: 'Audit log', loadComponent: () => import('./audit-page').then((m) => m.AuditPage) },
  { path: '**', redirectTo: '' },
];
