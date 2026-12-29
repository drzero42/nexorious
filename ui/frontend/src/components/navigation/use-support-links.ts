import { useTranslation } from 'react-i18next';
import { Bug, MessageCircleQuestionMark, FolderGit2, type LucideIcon } from 'lucide-react';

import { useVersion } from '@/hooks';
import { helpLinkProps, helpLinks } from '@/lib/help-links';
import { GITHUB_REPO_URL } from '@/lib/repo';

interface SupportLink {
  label: string;
  icon: LucideIcon;
  /** Leaves this server: shown with the external-link icon. */
  external: boolean;
  /** The attributes of its `<a>`; every support link opens in a new tab. */
  anchor: { href: string; target: string; rel: string };
}

const externalLinkProps = { target: '_blank', rel: 'noopener noreferrer' } as const;

/**
 * Where to get help and report problems: the same links in the sidebar's user
 * menu and in the navigation drawer's account section.
 */
export function useSupportLinks(): SupportLink[] {
  const { t } = useTranslation('shell');
  const { data: versionInfo } = useVersion();

  // The issue form asks for the version; fill it in when the server told us.
  const problemParams = new URLSearchParams({ template: 'problem.yml' });
  if (versionInfo?.version) problemParams.set('version', versionInfo.version);

  return [
    {
      label: t('supportLinks.helpAndFeedback'),
      icon: MessageCircleQuestionMark,
      external: false,
      anchor: { href: helpLinks.helpAndFeedback, ...helpLinkProps },
    },
    {
      label: t('supportLinks.reportProblem'),
      icon: Bug,
      external: true,
      anchor: { href: `${GITHUB_REPO_URL}/issues/new?${problemParams}`, ...externalLinkProps },
    },
    {
      label: t('supportLinks.github'),
      icon: FolderGit2,
      external: true,
      anchor: { href: GITHUB_REPO_URL, ...externalLinkProps },
    },
  ];
}
