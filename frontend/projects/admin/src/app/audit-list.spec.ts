import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { AuditEvent } from './admin-api';
import { AuditList } from './audit-list';

function ev(id: string): AuditEvent {
  return { id, occurred_at: '2026-12-01T10:00:00Z', actor: { id: 'a', name: 'admin' }, action: 'user.update', target: { id: 'alice', kind: 'user' }, related_id: null, detail: { name: id } };
}

describe('AuditList', () => {
  it('appends the next page and stops at next: null', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.componentRef.setInput('object', 'alice');
    fixture.detectChanges();
    http.expectOne('/api/audit?object=alice').flush({ items: [ev('e2')], next: 'e2' });
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const more = [...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Load more'));
    expect(more).toBeTruthy();
    more!.click();
    http.expectOne('/api/audit?object=alice&before=e2').flush({ items: [ev('e1')], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelectorAll('tbody tr').length).toBe(2);
    expect([...el.querySelectorAll('button')].some((b) => b.textContent?.includes('Load more'))).toBe(false);
    http.verify();
  });
});
