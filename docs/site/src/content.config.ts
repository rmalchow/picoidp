// The content contract (docs-site design.md Decision 2): docs/<section>/<slug>.md, flat, with
// title, description and order. The slug is the file name without .md, unchanged.
import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

const page = z.object({ title: z.string(), description: z.string(), order: z.number() });

// The name becomes a directory the Go binary embeds, and go:embed refuses names with ' : * ? etc.
const slug = /^[a-z0-9][a-z0-9-]*$/;

// base is resolved against docs/site/, so ../users is docs/users/.
const section = (dir: string) =>
  defineCollection({
    loader: glob({
      pattern: '*.md',
      base: `../${dir}`,
      generateId: ({ entry }) => {
        const id = entry.replace(/\.md$/, '');
        if (!slug.test(id)) throw new Error(`docs/${dir}/${entry}: file name must match ${slug.source}.md`);
        return id;
      },
    }),
    schema: page,
  });

export const collections = { users: section('users'), admin: section('admin') };
