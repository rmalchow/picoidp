import { bootstrapApplication } from '@angular/platform-browser';
import { ReferencePage } from './app/reference-page';
import { appConfig } from './app/app.config';

// Development only: `ng serve reference`. Not built into the apps (no route, no bundle of the apps).
bootstrapApplication(ReferencePage, appConfig).catch((err) => console.error(err));
