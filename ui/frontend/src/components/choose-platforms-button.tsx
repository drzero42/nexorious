import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PlatformChoices } from '@/components/platform-choices';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';

/**
 * Ends every list for choosing a copy's platform. It opens the choices of the
 * Profile page's Platforms card over the list, so nothing filled in is lost;
 * a new tab would leave the app when it is installed on a phone.
 */
export function ChoosePlatformsButton() {
  const { t } = useTranslation(['shell', 'profile', 'common']);
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null);
  return (
    <>
      <Button
        ref={buttonRef}
        type="button"
        variant="link"
        size="sm"
        className="h-auto min-h-6 p-0 whitespace-normal"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
      >
        {t('platformSelector.choosePlatforms')}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        {/* Only the platforms scroll: the title and Close stay in view. */}
        <DialogContent
          className="flex flex-col overflow-hidden"
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            buttonRef.current?.focus();
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('platforms.title', { ns: 'profile' })}</DialogTitle>
            <DialogDescription>{t('platforms.description', { ns: 'profile' })}</DialogDescription>
          </DialogHeader>
          <div className="-mx-6 min-h-0 overflow-y-auto px-6">
            <PlatformChoices />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              {t('close', { ns: 'common' })}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
