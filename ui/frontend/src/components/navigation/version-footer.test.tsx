import { describe, it, expect, vi, beforeEach } from 'vitest';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { render, screen } from '@testing-library/react';
import { VersionFooter } from './version-footer';

const mockUseVersion = vi.fn();
const mockUseChangelogUnseen = vi.fn();
const mockUseChangelogContent = vi.fn();
vi.mock('@/hooks', () => ({
  useVersion: () => mockUseVersion(),
  useChangelogUnseen: () => mockUseChangelogUnseen(),
  useChangelogContent: () => mockUseChangelogContent(),
  changelogKeys: { unseen: () => ['changelog', 'unseen'] },
}));

vi.mock('@tanstack/react-query', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-query')>();
  return {
    ...actual,
    useQueryClient: () => ({ invalidateQueries: vi.fn() }),
  };
});

describe('VersionFooter', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: false } });
    mockUseChangelogContent.mockReturnValue({ data: undefined, isLoading: false });
  });

  it('renders the update link when an update is available', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0',
        commit: 'abc1234',
        update_check_enabled: true,
        update_available: true,
        latest_version: '0.10.0',
        release_url: 'https://github.com/drzero42/nexorious/releases/tag/v0.10.0',
      },
    });
    render(<VersionFooter />);
    expect(screen.getByText('Version: 0.9.0')).toBeInTheDocument();
    const link = screen.getByRole('link', { name: /a newer version is available/i });
    expect(link).toHaveAttribute(
      'href',
      'https://github.com/drzero42/nexorious/releases/tag/v0.10.0',
    );
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('always renders the GitHub repository link', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0',
        commit: 'abc1234',
        update_check_enabled: true,
        update_available: false,
        latest_version: '',
        release_url: '',
      },
    });
    render(<VersionFooter />);
    const link = screen.getByRole('link', { name: /github/i });
    expect(link).toHaveAttribute('href', 'https://github.com/drzero42/nexorious');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('links to the Help & feedback guide page in a new tab', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0',
        commit: 'abc1234',
        update_check_enabled: false,
        update_available: false,
        latest_version: '',
        release_url: '',
      },
    });
    render(<VersionFooter />);
    const link = screen.getByRole('link', { name: /help & feedback/i });
    expect(link).toHaveAttribute('href', '/help/user/help-and-feedback/');
    expect(link).toHaveAttribute('target', '_blank');
  });

  it('links to the problem issue form with the running version filled in', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0+dev',
        commit: 'abc1234',
        update_check_enabled: false,
        update_available: false,
        latest_version: '',
        release_url: '',
      },
    });
    render(<VersionFooter />);
    const link = screen.getByRole('link', { name: /report a problem/i });
    expect(link).toHaveAttribute(
      'href',
      'https://github.com/drzero42/nexorious/issues/new?template=problem.yml&version=0.9.0%2Bdev',
    );
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('renders no update link when no update is available', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0',
        commit: 'abc1234',
        update_check_enabled: true,
        update_available: false,
        latest_version: '',
        release_url: '',
      },
    });
    render(<VersionFooter />);
    expect(screen.getByText('Version: 0.9.0')).toBeInTheDocument();
    expect(
      screen.queryByRole('link', { name: /a newer version is available/i }),
    ).not.toBeInTheDocument();
  });

  it('renders no update link when the release URL is missing', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0',
        commit: 'abc1234',
        update_check_enabled: true,
        update_available: true,
        latest_version: '0.10.0',
        release_url: '',
      },
    });
    render(<VersionFooter />);
    expect(screen.getByText('Version: 0.9.0')).toBeInTheDocument();
    expect(
      screen.queryByRole('link', { name: /a newer version is available/i }),
    ).not.toBeInTheDocument();
  });

  it('credits IGDB, and shows no version lines, while version data is missing', () => {
    mockUseVersion.mockReturnValue({ data: undefined });
    render(<VersionFooter />);
    expect(screen.getByRole('link', { name: /IGDB\.com/ })).toHaveAttribute(
      'href',
      'https://www.igdb.com/',
    );
    expect(screen.queryByText(/^Version:/)).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /report a problem/i })).not.toBeInTheDocument();
  });
});

// The Report a problem link names the issue form and one of its fields. GitHub
// ignores a template or field it doesn't know, so a rename would leave the link
// quietly opening the wrong form or dropping the version.
describe('the issue form Report a problem links to', () => {
  const form = path.resolve(__dirname, '../../../../../.github/ISSUE_TEMPLATE/problem.yml');

  it('exists and has a version input', () => {
    expect(existsSync(form)).toBe(true);
    expect(readFileSync(form, 'utf8')).toMatch(/^\s*id: version\s*$/m);
  });
});
