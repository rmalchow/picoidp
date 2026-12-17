import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { GO_TO } from '@idp/shared';
import { ENTRY_LOOP_MS, Reentry, adminUnauthorized } from './reentry';

describe('adminUnauthorized', () => {
  function setup() {
    sessionStorage.clear();
    const go = vi.fn();
    TestBed.configureTestingModule({
      providers: [provideHttpClient(withInterceptors([adminUnauthorized])), provideHttpClientTesting(), { provide: GO_TO, useValue: go }],
    });
    return { go, http: TestBed.inject(HttpClient), ctl: TestBed.inject(HttpTestingController), reentry: TestBed.inject(Reentry) };
  }

  it('sends a read answered 401 to the admin entry, returning to the current path', () => {
    const { go, http, ctl } = setup();
    http.get('/api/session').subscribe({ error: () => undefined });
    ctl.expectOne('/api/session').flush({ error: 'unauthenticated' }, { status: 401, statusText: 'Unauthorized' });
    expect(go).toHaveBeenCalledWith('/admin/login?return=' + encodeURIComponent(location.pathname));
  });

  it('does not send a read to the entry twice in a row, and says so instead', () => {
    const { go, http, ctl, reentry } = setup();
    for (let i = 0; i < 2; i++) {
      http.get('/api/session').subscribe({ error: () => undefined });
      ctl.expectOne('/api/session').flush({ error: 'unauthenticated' }, { status: 401, statusText: 'Unauthorized' });
    }
    expect(go).toHaveBeenCalledTimes(1);
    expect(reentry.failed()).toBe(true);
  });

  it('sends a read to the entry again once the loop window has passed', () => {
    const { reentry } = setup();
    expect(reentry.mayEnter(1_000_000)).toBe(true);
    expect(reentry.mayEnter(1_000_000 + ENTRY_LOOP_MS - 1)).toBe(false);
    expect(reentry.mayEnter(1_000_000 + ENTRY_LOOP_MS)).toBe(true);
  });

  it('keeps the page on a write answered 401 and offers re-entry until a request succeeds', () => {
    const { go, http, ctl, reentry } = setup();
    http.patch('/api/objects/x', { display_name: 'Alice' }).subscribe({ error: () => undefined });
    ctl.expectOne('/api/objects/x').flush({ error: 'unauthenticated' }, { status: 401, statusText: 'Unauthorized' });
    expect(go).not.toHaveBeenCalled();
    expect(reentry.needed()).toBe(true);
    http.patch('/api/objects/x', { display_name: 'Alice' }).subscribe();
    ctl.expectOne('/api/objects/x').flush({});
    expect(reentry.needed()).toBe(false);
  });

  it('leaves other errors alone', () => {
    const { go, http, ctl, reentry } = setup();
    http.delete('/api/objects/x').subscribe({ error: () => undefined });
    ctl.expectOne('/api/objects/x').flush({}, { status: 403, statusText: 'Forbidden' });
    expect(go).not.toHaveBeenCalled();
    expect(reentry.needed()).toBe(false);
  });
});
