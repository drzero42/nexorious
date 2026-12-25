import { createFileRoute, Outlet } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { AlertTriangle } from 'lucide-react';
import { RouteGuard } from '@/components/route-guard';
import { ThemeSync } from '@/components/theme/theme-sync';
import { LanguageSync } from '@/i18n/language-sync';
import { CommandMenuProvider } from '@/components/command-menu';
import { Sidebar, MobileNav } from '@/components/navigation';
import { useHealthStatus } from '@/hooks/use-health-status';
import { useAdminHealthWarnings } from '@/hooks/use-admin-health-warnings';
import { useAuth } from '@/providers';
import { useJobEndedWatch } from '@/hooks';
import { useSubmitShortcut } from '@/hooks/use-save-shortcut';
import { helpLinkProps, helpLinks } from '@/lib/help-links';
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

// A warning strip across the top of the page, in the warning tokens (the same
// palette as `Alert variant="warning"`); its text wraps on narrow screens.
function ShellBanner({ children }: { children: ReactNode }) {
  return (
    <div
      role="alert"
      className="flex items-start gap-2 border-b border-warning/40 bg-warning-muted px-4 py-3 text-sm text-foreground sm:px-6"
    >
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-warning" aria-hidden="true" />
      <p className="min-w-0 break-words">{children}</p>
    </div>
  );
}

/**
 * The signed-in app shell: navigation, warning banners and the page. The page
 * is the matched child route, or `children` where the router renders one
 * itself (the not-found view).
 */
export function AuthenticatedLayout({ children }: { children?: ReactNode }) {
  const { t } = useTranslation('shell');
  useWatchLibraryJobs();
  useSubmitShortcut();
  const { data: health } = useHealthStatus();
  const { user } = useAuth();
  const { data: adminWarnings } = useAdminHealthWarnings(!!user?.isAdmin);
  const privilegedDbRole = adminWarnings?.find((w) => w.code === 'db_role_privileged');
  const pgClientUnavailable = adminWarnings?.find((w) => w.code === 'pg_client_unavailable');

  return (
    <RouteGuard>
      <ThemeSync />
      <LanguageSync />
      <CommandMenuProvider>
        <div className="flex h-dvh flex-col md:flex-row">
          <MobileNav />
          <Sidebar />
          <div className="flex-1 flex flex-col md:ml-[calc(72px+env(safe-area-inset-left))] lg:ml-[calc(16rem+env(safe-area-inset-left))] min-h-0 min-w-0">
            {health?.igdb_status === 'not_configured' && (
              <ShellBanner>
                <Trans t={t} i18nKey="banners.igdbNotConfigured" components={bannerMarkup} />
              </ShellBanner>
            )}
            {health?.igdb_status === 'invalid_credentials' && (
              <ShellBanner>
                <Trans t={t} i18nKey="banners.igdbInvalidCredentials" components={bannerMarkup} />
              </ShellBanner>
            )}
            {privilegedDbRole && (
              <ShellBanner>
                <Trans
                  t={t}
                  i18nKey="banners.dbRolePrivileged"
                  values={{ role: privilegedDbRole.role }}
                  components={{
                    ...bannerMarkup,
                    fix: (
                      <a
                        href={helpLinks.databaseRoleWarning}
                        {...helpLinkProps}
                        className="underline"
                      />
                    ),
                  }}
                />
              </ShellBanner>
            )}
            {pgClientUnavailable && (
              <ShellBanner>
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
                      <a
                        href={helpLinks.postgresqlVersions}
                        {...helpLinkProps}
                        className="underline"
                      />
                    ),
                  }}
                />
              </ShellBanner>
            )}
            <main className="flex-1 overflow-auto min-h-0 min-w-0 pt-6 pr-[calc(1.5rem+env(safe-area-inset-right))] pb-[calc(1.5rem+env(safe-area-inset-bottom))] pl-[calc(1.5rem+env(safe-area-inset-left))] md:pl-6">
              {children ?? <Outlet />}
            </main>
          </div>
        </div>
      </CommandMenuProvider>
    </RouteGuard>
  );
}
