import type { Routes } from '@angular/router';

// The four sections; no administration of any kind lives in this app.
export const routes: Routes = [
  { path: 'apps', title: 'My apps', loadComponent: () => import('./apps').then((m) => m.Apps) },
  { path: 'groups', title: 'Groups', loadComponent: () => import('./groups').then((m) => m.Groups) },
  { path: 'profile', title: 'Profile', loadComponent: () => import('./profile').then((m) => m.ProfileSection) },
  { path: 'security', title: 'Security', loadComponent: () => import('./security').then((m) => m.Security) },
  { path: '**', redirectTo: 'apps' },
];
