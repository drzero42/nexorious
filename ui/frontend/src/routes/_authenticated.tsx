import { createFileRoute, Link, Outlet } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { RouteGuard } from '@/components/route-guard';
import { ThemeSync } from '@/components/theme/theme-sync';
import { LanguageSync } from '@/i18n/language-sync';
import { Sidebar, MobileNav } from '@/components/navigation';
import { useHealthStatus } from '@/hooks/use-health-status';
import { useAdminHealthWarnings } from '@/hooks/use-admin-health-warnings';
import { useAuth } from '@/providers';
import { useJobEndedWatch } from '@/hooks';
import { JobType } from '@/types';

export const Route = createFileRoute('/_authenticated')({
  component: AuthenticatedLayout,
});

// Notice an ended Import or Sync on any page, so the cached views it made stale
// refresh (#1679).
function useWatchLibraryJobs() {
  useJobEndedWatch(JobType.IMPORT);
  useJobEndedWatch(JobType.SYNC);
}

// The markup the warning banners' catalog text may use.
const bannerMarkup = { strong: <strong />, code: <code className="font-mono" /> };

/**
 * The signed-in app shell: navigation, warning banners and the page. The page
 * is the matched child route, or `children` where the router renders one
 * itself (the not-found view).
 */
export function AuthenticatedLayout({ children }: { children?: ReactNode }) {
  const { t } = useTranslation('shell');
  useWatchLibraryJobs();
  const { data: health } = useHealthStatus();
  const { user } = useAuth();
  const { data: adminWarnings } = useAdminHealthWarnings(!!user?.isAdmin);
  const privilegedDbRole = adminWarnings?.find((w) => w.code === 'db_role_privileged');
  const pgClientUnavailable = adminWarnings?.find((w) => w.code === 'pg_client_unavailable');

  return (
    <RouteGuard>
      <ThemeSync />
      <LanguageSync />
      <div className="flex h-screen flex-col md:flex-row">
        <MobileNav />
        <Sidebar />
        <div className="flex-1 flex flex-col md:ml-[72px] lg:ml-64 min-h-0 min-w-0">
          {health?.igdb_status === 'not_configured' && (
            <div
              role="alert"
              className="bg-amber-50 border-b border-amber-200 px-6 py-3 text-sm text-amber-800 dark:bg-amber-950 dark:border-amber-800 dark:text-amber-200"
            >
              <Trans t={t} i18nKey="banners.igdbNotConfigured" components={bannerMarkup} />
            </div>
          )}
          {health?.igdb_status === 'invalid_credentials' && (
            <div
              role="alert"
              className="bg-amber-50 border-b border-amber-200 px-6 py-3 text-sm text-amber-800 dark:bg-amber-950 dark:border-amber-800 dark:text-amber-200"
            >
              <Trans t={t} i18nKey="banners.igdbInvalidCredentials" components={bannerMarkup} />
            </div>
          )}
          {privilegedDbRole && (
            <div
              role="alert"
              className="bg-amber-50 border-b border-amber-200 px-6 py-3 text-sm text-amber-800 dark:bg-amber-950 dark:border-amber-800 dark:text-amber-200"
            >
              <Trans
                t={t}
                i18nKey="banners.dbRolePrivileged"
                values={{ role: privilegedDbRole.role }}
                components={{
                  ...bannerMarkup,
                  fix: (
                    <Link
                      to="/help/$slug"
                      params={{ slug: 'admin-guide' }}
                      hash="fixing-the-database-role-warning"
                      className="underline"
                    />
                  ),
                }}
              />
            </div>
          )}
          {pgClientUnavailable && (
            <div
              role="alert"
              className="bg-amber-50 border-b border-amber-200 px-6 py-3 text-sm text-amber-800 dark:bg-amber-950 dark:border-amber-800 dark:text-amber-200"
            >
              <Trans
                t={t}
                i18nKey="banners.pgClientUnavailable"
                values={{
                  server: pgClientUnavailable.server_version,
                  needed: pgClientUnavailable.needed,
                  found: pgClientUnavailable.found,
                }}
                components={{
                  ...bannerMarkup,
                  fix: (
                    <Link
                      to="/help/$slug"
                      params={{ slug: 'admin-guide' }}
                      hash="postgresql-versions"
                      className="underline"
                    />
                  ),
                }}
              />
            </div>
          )}
          <main className="flex-1 p-6 overflow-auto min-h-0 min-w-0">{children ?? <Outlet />}</main>
        </div>
      </div>
    </RouteGuard>
  );
}
