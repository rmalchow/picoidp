import { inject } from '@angular/core';
import { type KitSearchProvider, type KitSearchResult } from '@pico/pico-uikit';
import { type Kind, type ListObj, ToolsApi } from './tools/tools-api';

/** How many results each kind shows in the top bar's search before "All results". */
const LIMIT = 8;

/** The name a listing shows for an object: a user's display name, else its name. */
function title(o: ListObj): string {
  return o.display_name || o.name || o.username || o.email || o.id;
}

/**
 * One provider per kind of object for the top bar's global search (pico-uikit USAGE.md, section 21). The label is a
 * constant: the kit matches results on it. A failed request rejects, so the kit shows its failure line.
 */
export function kindProvider(kind: Kind, label: string): () => KitSearchProvider {
  return () => {
    const api = inject(ToolsApi);
    return {
      label,
      async search(query: string): Promise<readonly KitSearchResult[]> {
        const page = await api.search(query, { kinds: [kind], inactive: true, limit: LIMIT });
        return page.items.map((o) => ({
          id: o.id,
          title: title(o),
          // The folders above the object, without the root ("/"), as the object list shows them.
        detail: (o.path ?? []).filter((p) => p.name !== '/').map((p) => p.name).join(' › '),
        }));
      },
    };
  };
}
