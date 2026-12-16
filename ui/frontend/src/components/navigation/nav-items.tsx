import {
  LayoutDashboard,
  Library,
  Plus,
  Heart,
  RefreshCw,
  Tag,
  ListChecks,
  ArrowLeftRight,
  Users,
  Shield,
  Wrench,
  DatabaseBackup,
  Activity,
  HelpCircle,
  BookOpen,
  Stethoscope,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { NavItem, NavSection } from './types';
import { usePendingReviewCount } from '@/hooks/use-jobs';
import { helpLinks } from '@/lib/help-links';
import { useImportSources, useSmellSummary } from '@/hooks';

export function useNavItems() {
  const { t } = useTranslation('shell');
  const { data: reviewData } = usePendingReviewCount();
  const { data: importSources } = useImportSources();
  // Split the pending-review backlog by surface: registry-backed import sources
  // are reviewed on the Import/Export page, every other source (the sync
  // storefronts) on the Sync page.
  const importReviewCount = (importSources ?? []).reduce(
    (sum, s) => sum + (reviewData?.countsBySource?.[s.slug] ?? 0),
    0,
  );
  const syncReviewCount = Math.max(0, (reviewData?.pendingReviewCount ?? 0) - importReviewCount);

  const { data: smellSummary } = useSmellSummary();
  const inconsistencyCount = (smellSummary ?? [])
    .filter((c) => c.tier === 'inconsistency')
    .reduce((sum, c) => sum + c.count, 0);

  const mainItems: NavItem[] = [
    {
      href: '/dashboard',
      label: t('nav.dashboard'),
      icon: <LayoutDashboard className="h-4 w-4" />,
    },
    {
      href: '/games',
      label: t('nav.library'),
      icon: <Library className="h-4 w-4" />,
    },
    {
      href: '/wishlist',
      label: t('nav.wishlist'),
      icon: <Heart className="h-4 w-4" />,
    },
    {
      href: '/games/add',
      label: t('nav.addGame'),
      icon: <Plus className="h-4 w-4" />,
    },
    {
      href: '/sync',
      label: t('nav.sync'),
      icon: <RefreshCw className="h-4 w-4" />,
      badge: syncReviewCount,
    },
    {
      href: '/tags',
      label: t('nav.tags'),
      icon: <Tag className="h-4 w-4" />,
    },
    {
      href: '/pools',
      label: t('nav.planning'),
      icon: <ListChecks className="h-4 w-4" />,
    },
    {
      href: '/library-health',
      label: t('nav.libraryHealth'),
      icon: <Stethoscope className="h-4 w-4" />,
      badge: inconsistencyCount,
    },
    {
      href: '/import-export',
      label: t('nav.importExport'),
      icon: <ArrowLeftRight className="h-4 w-4" />,
      badge: importReviewCount,
    },
    {
      href: helpLinks.userGuide,
      fullPage: true,
      label: t('nav.help'),
      icon: <HelpCircle className="h-4 w-4" />,
    },
  ];

  const adminSection: NavSection = {
    label: t('nav.administration'),
    icon: <Shield className="h-4 w-4" />,
    items: [
      {
        href: '/admin',
        label: t('nav.adminDashboard'),
        icon: <LayoutDashboard className="h-4 w-4" />,
      },
      {
        href: '/admin/users',
        label: t('nav.userManagement'),
        icon: <Users className="h-4 w-4" />,
      },
      {
        href: '/admin/activity',
        label: t('nav.activity'),
        icon: <Activity className="h-4 w-4" />,
      },
      {
        href: '/admin/maintenance',
        label: t('nav.maintenance'),
        icon: <Wrench className="h-4 w-4" />,
      },
      {
        href: '/admin/backups',
        label: t('nav.backupRestore'),
        icon: <DatabaseBackup className="h-4 w-4" />,
      },
      {
        href: helpLinks.adminGuide,
        fullPage: true,
        label: t('nav.adminGuide'),
        icon: <BookOpen className="h-4 w-4" />,
      },
    ],
    defaultOpen: false,
  };

  // Every href in the navigation, so a link can tell whether a longer one wins.
  const navHrefs = [...mainItems, ...adminSection.items].map((item) => item.href);

  return { mainItems, adminSection, navHrefs };
}
