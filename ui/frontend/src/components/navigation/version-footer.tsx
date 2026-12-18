import { ExternalLink } from 'lucide-react';
import { Trans, useTranslation } from 'react-i18next';

import { helpLinkProps, helpLinks } from '@/lib/help-links';
import { GITHUB_REPO_URL } from '@/lib/repo';
import { useFooterNews } from './use-footer-news';
import { WhatsNew } from './whats-new';

const IGDB_URL = 'https://www.igdb.com/';

/**
 * The shell's footer: the IGDB credit, always, and the version with its links
 * once the server reports one.
 */
export function VersionFooter() {
  const { t } = useTranslation('shell');
  const { version, showWhatsNew, unseenChanges, updateUrl } = useFooterNews();

  const reportProblemUrl =
    version &&
    `${GITHUB_REPO_URL}/issues/new?${new URLSearchParams({
      template: 'problem.yml',
      version,
    })}`;

  return (
    <div className="px-4 pb-3 text-caption text-sidebar-muted-foreground">
      {version && (
        <>
          <div>{t('versionFooter.version', { version })}</div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <a
              href={GITHUB_REPO_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 underline hover:text-sidebar-foreground"
            >
              {t('versionFooter.github')}
              <ExternalLink className="h-3 w-3" />
            </a>
            <a
              href={helpLinks.helpAndFeedback}
              {...helpLinkProps}
              className="underline hover:text-sidebar-foreground"
            >
              {t('versionFooter.helpAndFeedback')}
            </a>
            <a
              href={reportProblemUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 underline hover:text-sidebar-foreground"
            >
              {t('versionFooter.reportProblem')}
              <ExternalLink className="h-3 w-3" />
            </a>
            {showWhatsNew && <WhatsNew hasUnseen={unseenChanges} />}
          </div>
          {updateUrl && (
            <a
              href={updateUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="underline hover:text-sidebar-foreground"
            >
              {t('versionFooter.updateAvailable')}
            </a>
          )}
        </>
      )}
      <div className={version ? 'mt-1' : undefined}>
        <Trans
          t={t}
          i18nKey="versionFooter.igdbCredit"
          components={{
            anchor: (
              <a
                href={IGDB_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="underline hover:text-sidebar-foreground"
              />
            ),
          }}
        />
      </div>
    </div>
  );
}
