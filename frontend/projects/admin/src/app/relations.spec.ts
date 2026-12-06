import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AdminApi, type DirObject, type GroupObj } from './admin-api';
import { Picker } from './picker';
import { Relations } from './relations';

const group = { id: 'g', kind: 'group', name: 'wiki-editors', description: '', folder_id: 'root', permissions: ['read', 'members'], created_at: '', updated_at: '' } as GroupObj;
const nina = { id: 'nina', kind: 'user', name: 'nina', permissions: ['read'] } as unknown as DirObject;

async function setup(items: unknown[] = []) {
  const api = { session: signal(null), members: vi.fn(async () => ({ items, next: null, total: items.length })), search: vi.fn(async () => ({ items: [], next: null, total: 0 })) };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(Relations);
  fixture.componentRef.setInput('mode', 'members');
  fixture.componentRef.setInput('obj', group);
  fixture.detectChanges();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const buttons = () => [...el.querySelectorAll<HTMLButtonElement>('.add-row button')].map((b) => b.textContent!.trim());
  return { fixture, el, buttons, api };
}

describe('Relations add row', () => {
  it('ends the list with only the search until a pick, then the form with Cancel and Add bottom right', async () => {
    const { fixture, el, buttons } = await setup();
    const row = el.querySelector('.add-row')!;
    expect(row).toBe(el.querySelector('section')!.querySelector('.rows ~ .add-row'));
    expect(row.querySelector('input')!.placeholder).toBe('Add…');
    expect(row.querySelector('input[type=date]')).toBeNull();
    expect(buttons()).toEqual([]);
    fixture.debugElement.query(By.directive(Picker)).componentInstance.picked.emit(nina);
    fixture.detectChanges();
    expect(row.textContent).toContain('nina');
    // the picked chips come first, then the search, then expiry and note
    expect([...row.children].map((c) => c.tagName.toLowerCase()).slice(0, 2)).toEqual(['ul', 'idp-picker']);
    expect(row.querySelector('input[type=date]')).not.toBeNull();
    expect([...row.querySelectorAll('.form-foot button')].map((b) => b.textContent!.trim())).toEqual(['Cancel', 'Add']);
    (row.querySelector('.form-foot button.ghost') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(row.querySelector('input[type=date]')).toBeNull();
    expect(row.textContent).not.toContain('nina');
  });

  it("shows a member's factor kinds", async () => {
    const walter = { id: 'w', kind: 'user', name: 'walter', permissions: ['read'], factors: { totp: true, passkeys: 2 } };
    const { el } = await setup([{ member: walter, expires_at: null, note: '' }]);
    expect([...el.querySelectorAll('.rows idp-chip .pill')].map((p) => p.textContent!.trim())).toEqual(['TOTP', 'Passkey ×2']);
  });

  it("keeps the member's pills on its chip and the entry's expiry and note in the entry column", async () => {
    const erin = { id: 'e', kind: 'user', name: 'erin', permissions: ['read'], factors: { totp: false, passkeys: 1 } };
    const { el } = await setup([{ member: erin, expires_at: '2027-03-31T23:59:59Z', note: 'Temporary' }]);
    const row = el.querySelector('.rows .row')!;
    expect([...row.querySelectorAll('idp-chip .pill')].map((p) => p.textContent!.trim())).toEqual(['Passkey']);
    const entry = row.querySelector('.row-meta.entry')!;
    expect([...entry.children].map((c) => c.textContent!.trim())).toEqual([expect.stringMatching(/^until /), 'Temporary']);
    expect(entry.textContent).not.toContain('Passkey');
  });

  it('marks a member whose email is not verified', async () => {
    const xena = { id: 'x', kind: 'user', name: 'xena', permissions: ['read'], factors: { totp: true, passkeys: 0 }, email_verified: false };
    const { el } = await setup([{ member: xena, expires_at: null, note: '' }]);
    expect([...el.querySelectorAll('.rows idp-chip .pill')].map((p) => p.textContent!.trim())).toEqual(['TOTP', 'Unverified']);
  });

  it('fetches members with the page size', async () => {
    const { api } = await setup();
    expect(api.members).toHaveBeenCalledWith('g', expect.objectContaining({ limit: 25 }));
  });
});
