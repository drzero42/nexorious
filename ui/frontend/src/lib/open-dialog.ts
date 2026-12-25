/**
 * Whether a dialog is open. A popover has the dialog role too, but it is not a
 * dialog to the user: the Command menu opens over it, and it closes.
 */
export function isDialogOpen(): boolean {
  const dialogs = document.querySelectorAll(
    ':is([role="dialog"], [role="alertdialog"])[data-state="open"]',
  );
  return [...dialogs].some((d) => !d.closest('[data-radix-popper-content-wrapper]'));
}
