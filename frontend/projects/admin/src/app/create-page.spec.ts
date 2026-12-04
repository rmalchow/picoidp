import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { AdminApi, type DirObject } from './admin-api';
import { CreatePage, bodyOf, filled } from './create-page';

const staff = { id: 'staff', kind: 'folder', name: 'staff', folder_id: 'root', permissions: ['read', 'create'], created_at: '', updated_at: '' } as DirObject;

describe('create rows', () => {
  it('builds bodies and refuses a missing required field', () => {
    expect(filled({ id: 1, v: { confidential: true } })).toBe(false);
    expect(bodyOf('client', { id: 1, v: { client_id: 'wiki', redirect_uris: ' https://a/cb  https://b/cb ' } })).toEqual({
      body: { grant_types: ['authorization_code', 'refresh_token'], client_id: 'wiki', display_name: '', redirect_uris: ['https://a/cb', 'https://b/cb'], confidential: false },
    });
    const r = bodyOf('user', { id: 1, v: { username: 'dave' } });
    expect('missing' in r && r.missing.key).toBe('email');
  });
});

describe('CreatePage', () => {
  it('creates row by row: a created row leaves, a refused one stays with its error', async () => {
    const create = vi.fn(async (_f: string, _k: string, body: Record<string, unknown>) => {
      if (body['name'] === 'taken') throw new HttpErrorResponse({ status: 409, error: { error: 'conflict', message: 'The name is taken.', field: 'name' } });
      return { ...staff, id: String(body['name']), kind: 'group', name: String(body['name']) } as DirObject;
    });
    const api = { session: signal(null), object: vi.fn(async () => staff), create, search: vi.fn(), children: vi.fn(async () => []) };
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const fixture = TestBed.createComponent(CreatePage);
    fixture.componentRef.setInput('kind', 'group');
    fixture.componentRef.setInput('folder', 'staff');
    fixture.detectChanges();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const type = (i: number, v: string) => {
      const input = el.querySelectorAll<HTMLInputElement>('.line')[i].querySelector('input')!;
      input.value = v;
      input.dispatchEvent(new Event('input'));
      fixture.detectChanges();
    };
    expect(el.querySelectorAll('.line').length).toBe(1);
    type(0, 'ops');
    type(1, 'taken');
    expect(el.querySelectorAll('.line').length).toBe(3); // an empty row always last
    const buttons = [...el.querySelectorAll<HTMLButtonElement>('.form-foot button')];
    expect(buttons.map((b) => b.textContent!.trim())).toEqual(['Cancel', 'Create 2']);
    buttons[1].click();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect(create).toHaveBeenCalledTimes(2);
    const lines = el.querySelectorAll('.line');
    expect(lines.length).toBe(2);
    expect(lines[0].querySelector('input')!.value).toBe('taken');
    expect(lines[0].textContent).toContain('The name is taken.');
    expect(el.querySelector('.done')!.textContent).toContain('ops');
  });
});

describe('CreatePage without a folder', () => {
  it('shows the rows, disabled until a folder is picked', async () => {
    const api = { session: signal(null), object: vi.fn(), create: vi.fn(), search: vi.fn(async () => ({ items: [], next: null })), children: vi.fn(async () => []) };
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
    const fixture = TestBed.createComponent(CreatePage);
    fixture.componentRef.setInput('kind', 'group');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('.rows-card.off')).not.toBeNull();
    expect([...el.querySelectorAll<HTMLInputElement>('.line input')].every((i) => i.disabled)).toBe(true);
    const create = [...el.querySelectorAll<HTMLButtonElement>('.form-foot button')].find((b) => b.textContent!.includes('Create'))!;
    expect(create.disabled).toBe(true);
  });
});
