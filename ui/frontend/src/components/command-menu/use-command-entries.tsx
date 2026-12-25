import type { ReactNode } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useQueries } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { FileJson, FileSpreadsheet, Keyboard, Plus, RefreshCw, User } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { OVERLAY_SHORTCUT, pageShortcut } from '@/components/keyboard-shortcuts/shortcuts';
import { useNavItems } from '@/components/navigation/nav-items';
import { connectionState } from '@/components/sync/connection/connection-state';
import { useExportCollection } from '@/hooks/use-import-export';
import { jobTypeStatusQueryOptions } from '@/hooks/use-jobs';
import { useAllStorefronts } from '@/hooks/use-platforms';
import { syncStatusQueryOptions, useSyncConfigs, useTriggerSync } from '@/hooks/use-sync';
import { helpLinkProps } from '@/lib/help-links';
import { useAuth } from '@/providers';
import { ExportFormat, JobType, type SyncStorefront } from '@/types';

/** A page to go to or a thing to do, with the app or with the current game. */
export interface CommandEntry {
  id: string;
  label: string;
  icon: ReactNode;
  /** The keys that do the same, pressed one after the other. */
  shortcut?: string[];
  /** Unavailable now, as its button on its own page is. */
  disabled?: boolean;
  /**
   * What the menu does when it is picked: `stay` open, or close and `return`
   * the focus to where it was. By default it closes and leaves the focus to
   * what opens.
   */
  then?: 'stay' | 'return';
  run: () => void;
}

/**
 * What the Command menu lists apart from what it finds: the pages of the
 * navigation, the profile and each connected storefront's sync page, then the
 * things to do.
 */
export function useCommandEntries(openShortcuts: () => void): {
  pages: CommandEntry[];
  actions: CommandEntry[];
} {
  const { t } = useTranslation(['shell', 'sync']);
  const navigate = useNavigate();
  const { user } = useAuth();
  const { mainItems, adminSection } = useNavItems();
  const { data: storefronts } = useAllStorefronts();
  const { data: syncConfigs } = useSyncConfigs();
  const { mutateAsync: triggerSync } = useTriggerSync();
  const { mutateAsync: exportCollection } = useExportCollection();

  const connected = (syncConfigs?.configs ?? []).filter((c) => c.connected);
  const displayName = (storefront: SyncStorefront) =>
    storefronts?.find((s) => s.name === storefront)?.display_name ?? storefront;
  // Fetched anew when the menu opens: what runs may have started elsewhere.
  const syncStatuses = useQueries({
    queries: connected.map((c) => ({
      ...syncStatusQueryOptions(c.storefront),
      refetchOnMount: 'always' as const,
    })),
  });
  const importOrExportRuns = useQueries({
    queries: [JobType.IMPORT, JobType.EXPORT].map((kind) => ({
      ...jobTypeStatusQueryOptions(kind),
      refetchOnMount: 'always' as const,
    })),
    combine: (results) => results.some((r) => r.data?.isActive),
  });

  const startSync = async (storefront: SyncStorefront, name: string) => {
    try {
      await triggerSync(storefront);
      toast.success(t('storefront.syncStarted', { ns: 'sync', name }));
    } catch (err) {
      toast.error(errorText(err, t('storefront.syncStartFailed', { ns: 'sync' })));
    }
  };

  // The Import/Export page shows the export's progress and its download.
  const startExport = async (format: ExportFormat) => {
    void navigate({ to: '/import-export' });
    try {
      const result = await exportCollection(format);
      toast.success(t('importExport.exportStarted', { ns: 'sync', count: result.estimated_items }));
    } catch (err) {
      toast.error(errorText(err, t('importExport.exportFailed', { ns: 'sync' })));
    }
  };

  const addGame = mainItems.find((item) => item.href === '/games/add');
  const navPages = [
    ...mainItems.filter((item) => item !== addGame),
    ...(user?.isAdmin ? adminSection.items : []),
  ];

  const pages: CommandEntry[] = [
    ...navPages.map((item) => ({
      id: `page:${item.href}`,
      label: item.label,
      icon: item.icon,
      shortcut: pageShortcut(item.href),
      run: () => {
        if (item.fullPage) window.open(item.href, helpLinkProps.target, helpLinkProps.rel);
        else void navigate({ to: item.href });
      },
    })),
    {
      id: 'page:/profile',
      label: t('account.profile'),
      icon: <User />,
      run: () => void navigate({ to: '/profile' }),
    },
    ...connected.map(({ storefront }) => ({
      id: `page:/sync/${storefront}`,
      label: t('commandMenu.storefrontPage', { storefront: displayName(storefront) }),
      icon: <RefreshCw />,
      run: () => void navigate({ to: '/sync/$storefront', params: { storefront } }),
    })),
  ];

  const actions: CommandEntry[] = [
    {
      id: 'do:add',
      label: addGame?.label ?? t('nav.addGame'),
      icon: <Plus />,
      shortcut: pageShortcut('/games/add'),
      run: () => void navigate({ to: '/games/add' }),
    },
    ...connected.map((config, i) => ({
      id: `do:sync:${config.storefront}`,
      label: t('commandMenu.syncStorefront', { storefront: displayName(config.storefront) }),
      icon: <RefreshCw />,
      disabled: !!syncStatuses[i]?.data?.isSyncing || !connectionState(config).canSync,
      run: () => void startSync(config.storefront, displayName(config.storefront)),
    })),
    ...[ExportFormat.JSON, ExportFormat.CSV].map((format) => ({
      id: `do:export:${format}`,
      label: t('commandMenu.exportAs', { format: format.toUpperCase() }),
      icon: format === ExportFormat.JSON ? <FileJson /> : <FileSpreadsheet />,
      disabled: importOrExportRuns,
      run: () => void startExport(format),
    })),
    {
      id: 'do:shortcuts',
      label: t('shortcuts.title'),
      icon: <Keyboard />,
      shortcut: [OVERLAY_SHORTCUT],
      run: openShortcuts,
    },
  ];

  return { pages, actions };
}
