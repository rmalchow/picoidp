import { ChangeDetectionStrategy, Component, effect, inject } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { KIND_ICON } from './rules';

/** The start view: the caller's roots as cards; the only root opened directly; none: nothing to administer. */
@Component({
  selector: 'idp-start',
  imports: [Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (api.session(); as s) {
      @if (s.roots.length === 0) {
        <section class="kit-section">
          <p>There is nothing this account may administer.</p>
          <p><a [href]="s.profile_url">My profile</a></p>
        </section>
      } @else {
        <h1>Where you can administer</h1>
        <div class="cards">
          @for (r of s.roots; track r.id) {
            <a class="kit-section card" [routerLink]="['/objects', r.id]"><idp-icon [name]="icon(r)" /> {{ r.name }}</a>
          }
        </div>
      }
    }
  `,
  styles: `
    .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr)); gap: var(--space-3); }
    .card { display: flex; align-items: center; gap: var(--space-2); text-decoration: none; color: var(--color-text); font-weight: 500; }
    .card:hover { border-color: var(--color-primary); }
  `,
})
export class Start {
  protected readonly api = inject(AdminApi);

  constructor() {
    const router = inject(Router);
    effect(() => {
      const roots = this.api.session()?.roots;
      if (roots?.length === 1) void router.navigate(['/objects', roots[0].id], { replaceUrl: true });
    });
  }

  protected icon(o: DirObject) {
    return KIND_ICON[o.kind];
  }
}
