import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { GO_TO, unauthorized } from './unauthorized';

describe('unauthorized', () => {
  it('sends a 401 to the sign-in page, returning to the current path', () => {
    const go = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([unauthorized])),
        provideHttpClientTesting(),
        { provide: GO_TO, useValue: go },
      ],
    });
    const errors: unknown[] = [];
    TestBed.inject(HttpClient).get('/api/me').subscribe({ error: (e) => errors.push(e) });
    TestBed.inject(HttpTestingController)
      .expectOne('/api/me')
      .flush({ error: 'unauthenticated' }, { status: 401, statusText: 'Unauthorized' });
    expect(go).toHaveBeenCalledWith('/login?return=' + encodeURIComponent(location.pathname));
    expect(errors.length).toBe(1);
  });

  it('leaves other errors alone', () => {
    const go = vi.fn();
    TestBed.configureTestingModule({
      providers: [provideHttpClient(withInterceptors([unauthorized])), provideHttpClientTesting(), { provide: GO_TO, useValue: go }],
    });
    TestBed.inject(HttpClient).get('/api/me').subscribe({ error: () => undefined });
    TestBed.inject(HttpTestingController).expectOne('/api/me').flush({}, { status: 403, statusText: 'Forbidden' });
    expect(go).not.toHaveBeenCalled();
  });
});
