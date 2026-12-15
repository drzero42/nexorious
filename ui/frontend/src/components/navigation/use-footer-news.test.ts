import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook } from '@testing-library/react';
import { useFooterNews } from './use-footer-news';

const mockUseVersion = vi.fn();
const mockUseChangelogUnseen = vi.fn();
vi.mock('@/hooks', () => ({
  useVersion: () => mockUseVersion(),
  useChangelogUnseen: () => mockUseChangelogUnseen(),
}));

const releaseUrl = 'https://github.com/drzero42/nexorious/releases/tag/v0.10.0';

describe('useFooterNews', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: false } });
  });

  it('has nothing to show while the version is unknown', () => {
    mockUseVersion.mockReturnValue({ data: undefined });
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: true } });
    expect(renderHook(() => useFooterNews()).result.current).toEqual({
      showWhatsNew: false,
      unseenChanges: false,
    });
  });

  it('reports unseen changes for a release build', () => {
    mockUseVersion.mockReturnValue({ data: { version: '0.9.0' } });
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: true } });
    const { result } = renderHook(() => useFooterNews());
    expect(result.current.showWhatsNew).toBe(true);
    expect(result.current.unseenChanges).toBe(true);
  });

  // A dev build has no What's new, so unseen entries must not light the
  // drawer button's dot: the drawer would have nothing new to show.
  it('reports no unseen changes for a build without What’s new', () => {
    mockUseVersion.mockReturnValue({ data: { version: 'main-20261215-fa22c90' } });
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: true } });
    const { result } = renderHook(() => useFooterNews());
    expect(result.current.showWhatsNew).toBe(false);
    expect(result.current.unseenChanges).toBe(false);
  });

  it('links the newer release when an update is available', () => {
    mockUseVersion.mockReturnValue({
      data: { version: '0.9.0', update_available: true, release_url: releaseUrl },
    });
    expect(renderHook(() => useFooterNews()).result.current.updateUrl).toBe(releaseUrl);
  });

  it('has no update link when the update has no release URL', () => {
    mockUseVersion.mockReturnValue({
      data: { version: '0.9.0', update_available: true, release_url: '' },
    });
    expect(renderHook(() => useFooterNews()).result.current.updateUrl).toBeUndefined();
  });
});
