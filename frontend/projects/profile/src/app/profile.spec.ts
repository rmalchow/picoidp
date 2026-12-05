import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { MeApi, type Profile } from './me-api';
import { ProfileSection } from './profile';

const HINT = 'Only an administrator can change this.';

function render(editable: string[]) {
  TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
  const profile: Profile = {
    id: 'a', username: 'alice', email: 'alice@example.org',
    display_name: 'Alice', given_name: 'Alice', family_name: 'Smith', avatar_url: null, editable,
  };
  TestBed.inject(MeApi).profile.set(profile);
  const fixture = TestBed.createComponent(ProfileSection);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  /** The field's cell: the div holding its label. */
  const field = (label: string) =>
    [...el.querySelectorAll('form > div')].find((d) => d.querySelector('label, .field-label')?.textContent?.trim() === label) as HTMLElement;
  const edit = () => {
    ([...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Edit')) as HTMLButtonElement).click();
    fixture.detectChanges();
  };
  return { el, field, edit };
}

describe('ProfileSection', () => {
  it('shows the email as text with the hint, also when the username is editable', () => {
    const { el, field, edit } = render(['display_name', 'given_name', 'family_name', 'username']);
    expect(field('Email').textContent).toContain('alice@example.org');
    expect(field('Email').textContent).toContain(HINT);
    expect(field('Username').textContent).not.toContain(HINT);

    edit();
    expect(field('Username').querySelector('input')).not.toBeNull();
    expect(field('Email').querySelector('input')).toBeNull();
    expect(field('Email').textContent).toContain(HINT);
    expect(el.querySelector('input#email')).toBeNull();
  });

  it('puts the hint under the username too when only the names are editable', () => {
    const { field } = render(['display_name', 'given_name', 'family_name']);
    expect(field('Username').textContent).toContain(HINT);
    expect(field('Email').textContent).toContain(HINT);
    expect(field('Display name').textContent).not.toContain(HINT);
  });
});
