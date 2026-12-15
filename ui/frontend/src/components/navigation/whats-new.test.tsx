import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { WhatsNew } from './whats-new';

const mockUseChangelogContent = vi.fn();
vi.mock('@/hooks', () => ({
  useChangelogContent: () => mockUseChangelogContent(),
  changelogKeys: { unseen: () => ['changelog', 'unseen'] },
}));

describe('WhatsNew', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseChangelogContent.mockReturnValue({ data: undefined, isLoading: false });
  });

  it('shows the dot when there are unseen entries', () => {
    render(<WhatsNew hasUnseen />);
    expect(screen.getByLabelText('new changelog entries')).toBeInTheDocument();
  });

  it('does not show the dot without unseen entries', () => {
    render(<WhatsNew hasUnseen={false} />);
    expect(screen.queryByLabelText('new changelog entries')).not.toBeInTheDocument();
  });
});
