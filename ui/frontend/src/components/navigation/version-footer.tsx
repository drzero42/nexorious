import { ExternalLink } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { GITHUB_REPO_URL } from '@/lib/repo';
import { useFooterNews } from './use-footer-news';
import { WhatsNew } from './whats-new';

export function VersionFooter() {
  const { t } = useTranslation('shell');
  const { version, showWhatsNew, unseenChanges, updateUrl } = useFooterNews();

  if (!version) return null;

  return (
    <div className="px-4 pb-3 text-caption text-sidebar-muted-foreground">
      <div>{t('versionFooter.version', { version })}</div>
      <div className="flex items-center gap-3">
        <a
          href={GITHUB_REPO_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1 underline hover:text-sidebar-foreground"
        >
          {t('versionFooter.github')}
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
    </div>
  );
}
