import { useChangelogUnseen, useVersion } from '@/hooks';
import { isValidRelease } from '@/lib/version-compare';

interface FooterNews {
  /** The running version; the footer shows nothing without it. */
  version?: string;
  /** What's new is shown only for a release build, whose changelog exists. */
  showWhatsNew: boolean;
  /** Changelog entries the user has not seen; only while What's new is shown. */
  unseenChanges: boolean;
  /** The newer release to link to, when the update check found one. */
  updateUrl?: string;
}

/**
 * What the version footer shows, decided once: the footer renders it, and
 * the navigation drawer's button marks it with a dot while the drawer is
 * closed, so the dot never promises something the footer does not show.
 */
export function useFooterNews(): FooterNews {
  const { data: versionInfo } = useVersion();
  const { data: unseen } = useChangelogUnseen();

  const version = versionInfo?.version || undefined;
  if (!version) return { showWhatsNew: false, unseenChanges: false };

  const showWhatsNew = isValidRelease(version);
  return {
    version,
    showWhatsNew,
    unseenChanges: showWhatsNew && unseen?.has_unseen === true,
    updateUrl: (versionInfo?.update_available && versionInfo.release_url) || undefined,
  };
}
