/**
 * Opens a modal dialog (the native `<dialog>`, showModal: the rest of the page is inert and Escape closes it) and gives
 * the focus back to the element that had it before the dialog opened, when the dialog closes (UI-7, picorules ui.md).
 * The opener is the button the person pressed: it keeps the focus whether the dialog closes by a button in it, by Escape,
 * or by the code that opened it. An opener that has left the page gets no focus.
 *
 * Worked example: the "Add a passkey" button of the profile (`profile/src/app/mfa.ts`) calls `showDialog(d)` with its
 * `<dialog #handover>`; the focus is on the button, then in the panel. When the passkey prompt answers, the panel closes,
 * and the focus is on the button again, so a keyboard user is where they were.
 */
export function showDialog(d: HTMLDialogElement): void {
  const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  d.addEventListener('close', () => {
    if (opener?.isConnected) opener.focus();
  }, { once: true });
  d.showModal();
}
