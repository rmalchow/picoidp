import { getCollection } from 'astro:content';

export type SectionKey = 'users' | 'admin';

export interface Section {
  key: SectionKey;
  title: string;
  nav: string;
  blurb: string;
}

export const sections: Section[] = [
  {
    key: 'users',
    title: 'User guide',
    nav: 'User guide',
    blurb: 'Using the idp: signing in and My profile, and administering the directory, applications and sign-in in the admin app.',
  },
  {
    key: 'admin',
    title: 'Administrator guide',
    nav: 'Admin guide',
    blurb: 'Running the idp: installation, configuration, mail, keys and secrets, operations and security.',
  },
];

export const section = (key: string): Section => {
  const s = sections.find((x) => x.key === key);
  if (!s) throw new Error(`unknown section ${key}`);
  return s;
};

export const href = (key: SectionKey, slug?: string) => `/docs/${key}/${slug ? slug + '/' : ''}`;

// A section's pages by order, ties by title.
export async function pagesOf(key: SectionKey) {
  const pages = await getCollection(key);
  return pages.sort((a, b) => a.data.order - b.data.order || a.data.title.localeCompare(b.data.title));
}
