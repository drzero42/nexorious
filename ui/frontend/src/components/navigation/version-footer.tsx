import { Trans, useTranslation } from 'react-i18next';

import { useFooterNews } from './use-footer-news';
import { WhatsNew } from './whats-new';

const IGDB_URL = 'https://www.igdb.com/';

/**
 * The shell's footer: the IGDB credit, always, and the version with its news
 * once the server reports one. Help and GitHub links are not here but with the
 * account links (`useSupportLinks`).
 */
export function VersionFooter() {
  const { t } = useTranslation('shell');
  const { version, showWhatsNew, unseenChanges, updateUrl } = useFooterNews();

  return (
    <div className="px-4 pb-3 text-caption text-sidebar-muted-foreground">
      {version && (
        <>
          <div className="flex min-h-6 items-center gap-1.5">
            {/* A development build's version is long: cut it, never wrap it. */}
            <span className="truncate" title={t('versionFooter.version', { version })}>
              {version}
            </span>
            {showWhatsNew && (
              <>
                <span aria-hidden="true">·</span>
                <WhatsNew hasUnseen={unseenChanges} />
              </>
            )}
          </div>
          {updateUrl && (
            <a
              href={updateUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="flex min-h-6 items-center text-sidebar-foreground hover:underline"
            >
              {t('versionFooter.updateAvailable')}
            </a>
          )}
        </>
      )}
      <div>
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
