import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { AuditEvent } from './admin-api';
import { AuditList, actionLabel, detailLines, subject } from './audit-list';

function ev(id: string): AuditEvent {
  return { id, occurred_at: '2026-12-01T10:00:00Z', actor: { id: null, name: 'system' }, action: 'user.update', target: { id: 'alice', kind: 'user', name: 'alice' }, related_id: null, detail: { name: id } };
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
    expect(el.textContent).not.toContain('Target'); // an object's own log hides the column
    more!.click();
    http.expectOne('/api/audit?object=alice&before=e2').flush({ items: [ev('e1')], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelectorAll('[role=listitem]').length).toBe(2);
    expect([...el.querySelectorAll('button')].some((b) => b.textContent?.includes('Load more'))).toBe(false);
    http.verify();
  });

  it('marks a deleted target, not as a link', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.detectChanges();
    const gone = { ...ev('e1'), action: 'user.delete', target: { id: 'dave', kind: 'user' as const, name: 'dave', deleted: true, permissions: [] } };
    http.expectOne('/api/audit').flush({ items: [gone], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    const target = (fixture.nativeElement as HTMLElement).querySelector('.target')!;
    expect(target.textContent).toContain('dave');
    expect(target.textContent).toContain('Deleted');
    expect(target.querySelector('a')).toBeNull();
  });
});

describe('detailLines', () => {
  it('shows changes as transitions, drops empty values, shortens ids, names references', () => {
    const lines = detailLines({
      changes: { enabled: [true, false], display_name: ['Alice', 'Alice Smith'] },
      note: '',
      expires_at: null,
      removed: [],
      entry: '0193b2aa-1111-7222-8333-444455556666',
      principal: { id: 'g', kind: 'group', name: 'eng-admins' },
      group: { id: 'h', name: 'oncall' },
      inherit: [false, true],
    });
    expect(lines.map((l) => l.key)).toEqual(['enabled', 'display_name', 'entry', 'principal', 'group', 'inherit']);
    expect(lines[0]).toEqual({ key: 'enabled', from: 'true', to: 'false' });
    expect(lines[2]).toEqual({ key: 'entry', text: '0193b2aa…', title: '0193b2aa-1111-7222-8333-444455556666' });
    expect(lines[3].refs?.[0]).toMatchObject({ name: 'eng-admins', hint: 'group' });
    expect(lines[4].refs?.[0]).toMatchObject({ name: 'oncall', hint: 'group' });
    expect(lines[5]).toEqual({ key: 'inherit', from: 'false', to: 'true' });
  });

  it('names actions in words with a tone, and sums up the subject', () => {
    expect(actionLabel('membership.add')).toEqual({ text: 'Membership added', tone: '+' });
    expect(actionLabel('acl.revoke')).toEqual({ text: 'Access revoked', tone: '-' });
    expect(actionLabel('user.password.reset.request').text).toBe('Password reset requested');
    expect(actionLabel('client.principals').text).toBe('Who may sign in changed');
    expect(subject({ action: 'membership.add', detail: { member: { id: 'n', kind: 'user', name: 'nina' } } })).toBe('+ nina');
    expect(subject({ action: 'acl.grant', detail: { permission: 'create', principal: { id: 'h', kind: 'group', name: 'hr' } } })).toBe('+ create for hr');
    expect(subject({ action: 'client.principals', detail: { added: [{ id: 'f', kind: 'group', name: 'finance' }], removed: [] } })).toBe('+ finance');
  });
});
