import { Routes } from '@angular/router';
import { Apps } from './apps';
import { Groups } from './groups/groups';
import { ProfilePage } from './profile-page/profile-page';
import { Security } from './security/security';

/** The four sections of the profile. No administration lives in this app. */
export const routes: Routes = [
  { path: 'apps', title: 'My apps · PicoIDP', component: Apps },
  { path: 'groups', title: 'My groups · PicoIDP', component: Groups, data: { which: 'mine' } },
  { path: 'groups/available', title: 'Available groups · PicoIDP', component: Groups, data: { which: 'available' } },
  { path: 'profile', title: 'Profile · PicoIDP', component: ProfilePage },
  { path: 'security', title: 'Security · PicoIDP', component: Security },
  { path: '**', redirectTo: 'apps' },
];
