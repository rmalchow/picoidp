import type { Routes } from '@angular/router';
import { t } from './i18n';

// The four sections; no administration of any kind lives in this app.
export const routes: Routes = [
  { path: 'apps', title: () => t('nav.apps'), loadComponent: () => import('./apps').then((m) => m.Apps) },
  {
    path: 'groups',
    title: () => t('nav.groups'),
    loadComponent: () => import('./groups').then((m) => m.Groups),
    children: [
      { path: 'mine', data: { which: 'mine' }, loadComponent: () => import('./groups').then((m) => m.GroupList) },
      { path: 'available', data: { which: 'available' }, loadComponent: () => import('./groups').then((m) => m.GroupList) },
      { path: '', pathMatch: 'full', redirectTo: 'mine' },
      { path: '**', redirectTo: 'mine' },
    ],
  },
  { path: 'profile', title: () => t('nav.profile'), loadComponent: () => import('./profile').then((m) => m.ProfileSection) },
  { path: 'security', title: () => t('nav.security'), loadComponent: () => import('./security').then((m) => m.Security) },
  { path: '**', redirectTo: 'apps' },
];
