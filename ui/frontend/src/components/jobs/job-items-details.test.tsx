import { beforeEach, describe, it, expect, vi } from 'vitest';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { render, screen } from '@/test/test-utils';
import { JobItemsDetails } from './job-items-details';
import { JobStatus, type JobItem } from '@/types';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, params }: { children: React.ReactNode; params: { id: string } }) => (
    <a href={`/games/${params.id}`}>{children}</a>
  ),
}));

const { mutation, retryAll, item } = vi.hoisted(() => ({
  mutation: () => ({ mutateAsync: () => Promise.resolve(), isPending: false }),
  retryAll: vi.fn(),
  item: { current: {} as Partial<JobItem> },
}));
vi.mock('@/hooks', () => ({
  useJobItems: () => ({
    data: {
      items: [item.current],
      total: 1,
      pages: 1,
    },
    isLoading: false,
    refetch: vi.fn(),
  }),
  useRetryFailedItems: () => ({ mutateAsync: retryAll, isPending: false }),
  useRetryJobItem: mutation,
  useResolveJobItem: mutation,
  useSkipJobItem: mutation,
}));

vi.mock('@/components/sync/igdb-match-dialog', () => ({ IGDBMatchDialog: () => null }));

const progress = {
  pending: 0,
  completed: 3,
  pendingReview: 0,
  skipped: 0,
  failed: 1,
  cancelled: 2,
};

beforeEach(() => {
  item.current = { id: 'i1', sourceTitle: 'Broken Game', errorMessage: 'boom' };
});

describe('JobItemsDetails retry', () => {
  it('offers retry for the failed items of a completed job', () => {
    render(<JobItemsDetails jobId="j1" progress={progress} jobStatus={JobStatus.COMPLETED} />);
    expect(screen.getByText('Retry All')).toBeInTheDocument();
    expect(screen.getByTitle('Retry')).toBeInTheDocument();
  });

  // A failed or cancelled Job is never reopened (the server answers 409), and
  // an active one is still being worked.
  it.each([JobStatus.FAILED, JobStatus.CANCELLED, JobStatus.PROCESSING])(
    'offers no retry for a %s job',
    (status) => {
      render(<JobItemsDetails jobId="j1" progress={progress} jobStatus={status} />);
      expect(screen.queryByText('Retry All')).not.toBeInTheDocument();
      expect(screen.queryByTitle('Retry')).not.toBeInTheDocument();
    },
  );

  // The server's message is English for other clients; the toast is the SPA's own.
  it('says how many items Retry All queued, in its own words', async () => {
    retryAll.mockResolvedValue({ success: true, message: 'server-written', retriedCount: 1 });
    render(<JobItemsDetails jobId="j1" progress={progress} jobStatus={JobStatus.COMPLETED} />);
    await userEvent.click(screen.getByText('Retry All'));

    await vi.waitFor(() => expect(toast.success).toHaveBeenCalledWith('Retrying 1 failed item'));
  });

  it('lists cancelled items in a section of their own', () => {
    render(<JobItemsDetails jobId="j1" progress={progress} jobStatus={JobStatus.CANCELLED} />);
    expect(screen.getByText('Cancelled')).toBeInTheDocument();
  });
});

describe('JobItemsDetails library entry', () => {
  // Only the Completed section has items, and it starts closed.
  async function showCompleted(shown: Partial<JobItem>) {
    item.current = { id: 'i1', ...shown };
    render(
      <JobItemsDetails
        jobId="j1"
        progress={{ ...progress, failed: 0, cancelled: 0 }}
        jobStatus={JobStatus.COMPLETED}
      />,
    );
    await userEvent.click(screen.getByText('Completed'));
  }

  it('links to the entry by its title, with the source title beside it', async () => {
    await showCompleted({
      sourceTitle: 'Metroid Prime (Switch)',
      libraryEntryId: 'ug-1',
      libraryEntryTitle: 'Metroid Prime',
    });
    expect(screen.getByRole('link', { name: 'Metroid Prime' })).toHaveAttribute(
      'href',
      '/games/ug-1',
    );
    expect(screen.getByText('Metroid Prime (Switch)')).toBeInTheDocument();
  });

  it('shows a title the entry and the source share once', async () => {
    await showCompleted({
      sourceTitle: 'Hades',
      libraryEntryId: 'ug-1',
      libraryEntryTitle: 'Hades',
    });
    expect(screen.getAllByText('Hades')).toHaveLength(1);
  });

  it('shows only the source title, without a link, when there is no entry', async () => {
    await showCompleted({ sourceTitle: 'Celeste', libraryEntryId: null, libraryEntryTitle: null });
    expect(screen.getByText('Celeste')).toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });
});
