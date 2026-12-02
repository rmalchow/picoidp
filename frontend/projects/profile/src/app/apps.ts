import { ChangeDetectionStrategy, Component } from '@angular/core';

/** My apps: the applications the user may sign in to. Filled by the oidc change. */
@Component({
  selector: 'idp-apps',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <h2>My apps</h2>
      <p class="muted">No applications yet.</p>
    </section>
  `,
})
export class Apps {}
