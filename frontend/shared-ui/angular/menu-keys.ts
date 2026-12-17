/**
 * The keys of an open menu (the user menu, the language menu): the arrows, Home and End move among
 * items, Escape closes and returns the focus to the menu's button, Tab closes and moves on from it.
 */
export function menuKey(e: KeyboardEvent, items: HTMLElement[], close: () => void): void {
  const i = items.indexOf(document.activeElement as HTMLElement);
  switch (e.key) {
    case 'ArrowDown':
      e.preventDefault();
      items[(i + 1) % items.length]?.focus();
      break;
    case 'ArrowUp':
      e.preventDefault();
      items[(i - 1 + items.length) % items.length]?.focus();
      break;
    case 'Home':
      e.preventDefault();
      items[0]?.focus();
      break;
    case 'End':
      e.preventDefault();
      items.at(-1)?.focus();
      break;
    case 'Escape':
      e.preventDefault();
      close();
      break;
    case 'Tab':
      close(); // the Tab then moves on from the button
      break;
  }
}
