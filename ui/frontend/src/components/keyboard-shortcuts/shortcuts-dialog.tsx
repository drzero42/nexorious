import type { ComponentProps } from 'react';
import { Link } from '@tanstack/react-router';
import { Trans, useTranslation } from 'react-i18next';
import { commandMenuKeys } from '@/components/command-menu/shortcut';
import { commandKey } from '@/lib/command-key';
import { useNavItems } from '@/components/navigation/nav-items';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { ShortcutKeys } from './shortcut-keys';
import { GAME_SHORTCUTS, OVERLAY_SHORTCUT, pageShortcut, REVIEW_SHORTCUTS } from './shortcuts';
import { useShortcutsEnabled } from './use-shortcuts';

interface Row {
  label: string;
  keys: string[];
  between?: string;
}

interface ShortcutsDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus: ComponentProps<typeof DialogContent>['onCloseAutoFocus'];
}

/** The overlay that lists every keyboard shortcut. */
export function ShortcutsDialog({ open, onOpenChange, onCloseAutoFocus }: ShortcutsDialogProps) {
  const { t } = useTranslation(['shell', 'common', 'sync']);
  const { mainItems } = useNavItems();
  const enabled = useShortcutsEnabled();
  const then = t('shortcuts.then');
  const or = t('shortcuts.or');

  const groups: { heading: string; rows: Row[] }[] = [
    {
      heading: t('commandMenu.goTo'),
      rows: mainItems.flatMap(({ href, label }) => {
        const keys = pageShortcut(href);
        return keys ? [{ label, keys, between: then }] : [];
      }),
    },
    {
      heading: t('shortcuts.lists'),
      rows: [
        { label: t('shortcuts.next'), keys: ['J'] },
        { label: t('shortcuts.previous'), keys: ['K'] },
        { label: t('shortcuts.move'), keys: ['←', '↑', '↓', '→'] },
        { label: t('shortcuts.open'), keys: ['Enter'] },
        { label: t('shortcuts.dropFocus'), keys: ['Esc'] },
        { label: t('shortcuts.drag'), keys: [t('shortcuts.space')] },
      ],
    },
    {
      heading: t('shortcuts.currentGame'),
      rows: [
        { label: t('commandMenu.game.statusTitle'), keys: [GAME_SHORTCUTS.status] },
        { label: t('commandMenu.pools'), keys: [GAME_SHORTCUTS.pools] },
        { label: t('commandMenu.game.tagsTitle'), keys: [GAME_SHORTCUTS.tags] },
        { label: t('shortcuts.love'), keys: [GAME_SHORTCUTS.love] },
        { label: t('edit', { ns: 'common' }), keys: [GAME_SHORTCUTS.edit] },
      ],
    },
    {
      heading: t('shortcuts.review'),
      rows: [
        { label: t('shortcuts.nextUnmatched'), keys: ['J', '↓'], between: or },
        { label: t('shortcuts.previousUnmatched'), keys: ['K', '↑'], between: or },
        {
          label: t('externalGames.findMatch', { ns: 'sync' }),
          keys: [REVIEW_SHORTCUTS.match, 'Enter'],
          between: or,
        },
        { label: t('externalGames.skip', { ns: 'sync' }), keys: [REVIEW_SHORTCUTS.skip] },
      ],
    },
    {
      heading: t('shortcuts.general'),
      rows: [
        { label: t('commandMenu.title'), keys: commandMenuKeys.label.split(' ') },
        { label: t('shortcuts.save'), keys: [commandKey.label, 'Enter'] },
        { label: t('shortcuts.search'), keys: ['/'] },
        { label: t('shortcuts.title'), keys: [OVERLAY_SHORTCUT] },
      ],
    },
  ];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl" onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>{t('shortcuts.title')}</DialogTitle>
          <DialogDescription>
            <Trans
              t={t}
              i18nKey={enabled ? 'shortcuts.on' : 'shortcuts.off'}
              components={{
                profile: (
                  <Link
                    to="/profile"
                    onClick={() => onOpenChange(false)}
                    className="text-primary underline underline-offset-4"
                  />
                ),
              }}
            />
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-x-8 gap-y-6 sm:grid-cols-2">
          {groups.map(({ heading, rows }) => (
            <section key={heading}>
              <h3 className="mb-2 text-sm font-medium text-muted-foreground">{heading}</h3>
              <dl className="space-y-1.5 text-sm">
                {rows.map(({ label, keys, between }) => (
                  <div key={label} className="flex items-center justify-between gap-4">
                    <dt>{label}</dt>
                    <dd>
                      <ShortcutKeys keys={keys} between={between} />
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}
