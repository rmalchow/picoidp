import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { AdminApi, type DirObject } from './admin-api';
import { CreatePage, bodyOf, guessFromEmail } from './create-page';

const staff = { id: 'staff', kind: 'folder', name: 'staff', folder_id: 'root', permissions: ['read', 'create'], created_at: '', updated_at: '' } as DirObject;

describe('create body', () => {
  it('builds the body and names a missing required field', () => {
    expect(bodyOf('client', { client_id: ' wiki ' })).toEqual({
      body: { grant_types: ['authorization_code', 'refresh_token'], client_id: 'wiki', display_name: '', confidential: false },
    });
    const r = bodyOf('user', { username: 'dave' });
    expect('missing' in r && r.missing.key).toBe('email');
  });

  it('guesses names from an email address', () => {
    expect(guessFromEmail('a.b@foo')).toEqual({ username: 'a.b', display_name: 'a.b', given_name: 'a', family_name: 'b' });
    expect(guessFromEmail('aa@foo')).toEqual({ username: 'aa', display_name: 'aa', given_name: 'aa', family_name: '' });
    expect(guessFromEmail('')).toEqual({ username: '', display_name: '', given_name: '', family_name: '' });
  });
});

function setup(api: Record<string, unknown>, folder?: string) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), search: vi.fn(async () => ({ items: [], next: null })), children: vi.fn(async () => ({ items: [], next: null, total: 0 })), ...api } }] });
  const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(CreatePage);
  fixture.componentRef.setInput('kind', 'client');
  if (folder) fixture.componentRef.setInput('folder', folder);
  fixture.detectChanges();
  return { fixture, navigate, el: fixture.nativeElement as HTMLElement };
}

const settle = async (f: { detectChanges(): void }) => {
  await new Promise((r) => setTimeout(r));
  f.detectChanges();
};

describe('CreatePage', () => {
  it('asks only for what the object is created with, then opens its page', async () => {
    const create = vi.fn(async () => ({ ...staff, id: 'c1', kind: 'client', name: 'wiki', permissions: ['read'] }) as DirObject);
    const { fixture, navigate, el } = setup({ object: vi.fn(async () => staff), create }, 'staff');
    await settle(fixture);
    expect([...el.querySelectorAll('.fields .col-label')].map((l) => l.textContent!.replace('*', '').trim())).toEqual(['Client id', 'Display name', 'Confidential']);
    const input = el.querySelector<HTMLInputElement>('#new-client_id')!;
    input.value = 'wiki';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    el.querySelector<HTMLButtonElement>('.form-foot button.primary')!.click();
    await settle(fixture);
    expect(create).toHaveBeenCalledWith('staff', 'client', expect.objectContaining({ client_id: 'wiki' }));
    expect(navigate).toHaveBeenCalledWith(['/objects', 'c1', 'attributes']);
  });

  it('keeps a refusal on the form, naming the field', async () => {
    const create = vi.fn(async () => {
      throw new HttpErrorResponse({ status: 409, error: { error: 'conflict', message: 'The client id is taken.', field: 'client_id' } });
    });
    const { fixture, navigate, el } = setup({ object: vi.fn(async () => staff), create }, 'staff');
    await settle(fixture);
    const input = el.querySelector<HTMLInputElement>('#new-client_id')!;
    input.value = 'taken';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    el.querySelector<HTMLButtonElement>('.form-foot button.primary')!.click();
    await settle(fixture);
    expect(navigate).not.toHaveBeenCalled();
    expect(el.querySelector('.form-foot')!.textContent).toContain('The client id is taken.');
    expect(input.getAttribute('aria-invalid')).toBe('true');
  });

  it("shows a confidential client's secret before opening its page", async () => {
    const create = vi.fn(async () => ({ ...staff, id: 'c1', kind: 'client', name: 'wiki', permissions: ['read'], secret: 's3cr3t' }) as unknown as DirObject);
    const { fixture, navigate, el } = setup({ object: vi.fn(async () => staff), create }, 'staff');
    await settle(fixture);
    const input = el.querySelector<HTMLInputElement>('#new-client_id')!;
    input.value = 'wiki';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    el.querySelector<HTMLButtonElement>('.form-foot button.primary')!.click();
    await settle(fixture);
    expect(navigate).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Client wiki created');
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.trim() === 'Continue')!.click();
    expect(navigate).toHaveBeenCalledWith(['/objects', 'c1', 'attributes']);
  });

  it('disables the fields until a folder is picked', () => {
    const { el } = setup({ object: vi.fn(), create: vi.fn() });
    expect(el.querySelector('.card.off')).not.toBeNull();
    expect([...el.querySelectorAll<HTMLInputElement>('.fields input')].every((i) => i.disabled)).toBe(true);
    expect(el.querySelector<HTMLButtonElement>('.form-foot button.primary')!.disabled).toBe(true);
  });
});
