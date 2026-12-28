import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { JobStatus, JobType } from '@/types';
import { MaintenancePage } from './maintenance';

const h = vi.hoisted(() => ({ status: 'completed' as string }));

vi.mock('@tanstack/react-router', () => ({
  createFileRoute: () => () => ({}),
  Link: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
  useNavigate: () => vi.fn(),
}));
vi.mock('@tanstack/react-query', () => ({
  useQueryClient: () => ({ invalidateQueries: vi.fn(), clear: vi.fn() }),
}));
vi.mock('@/providers', () => ({ useAuth: () => ({ user: { isAdmin: true } }) }));
vi.mock('@/hooks/use-health-status', () => ({
  useHealthStatus: () => ({ data: { igdb_status: 'ok' } }),
}));
vi.mock('@/api/admin', () => ({}));
vi.mock('@/hooks', () => ({
  // Which Job is displayed is the module's rule (use-displayed-job.test.ts);
  // the page is handed an Ended refresh.
  useDisplayedJob: () => ({
    job: {
      id: 'job1',
      jobType: JobType.METADATA_REFRESH,
      status: h.status,
      isTerminal: true,
      progress: {
        pending: 0,
        completed: 1,
        pendingReview: 0,
        skipped: 0,
        failed: 1,
        cancelled: 0,
      },
    },
    isOpen: false,
    isEnded: true,
    cancel: vi.fn(),
    isCancelling: false,
    startNew: vi.fn(),
  }),
  markJobTypeActive: vi.fn(),
}));
vi.mock('@/components/price-tracking/price-tracking-switch', () => ({
  PriceTrackingSwitch: () => null,
}));
vi.mock('@/components/jobs', () => ({
  JobProgressCard: () => <div data-testid="job-progress-card" />,
  RecentActivity: () => null,
  JobItemsDetails: ({ jobStatus }: { jobStatus: string }) => (
    <div data-testid="job-items-details" data-job-status={jobStatus} />
  ),
}));

// The page hands the refresh Job's status to the item details, which offer a
// retry only for a completed Job: a failed or cancelled refresh is never
// reopened.
describe('MaintenancePage item details', () => {
  it.each([JobStatus.COMPLETED, JobStatus.FAILED, JobStatus.CANCELLED])(
    'passes a %s job status through',
    (status) => {
      h.status = status;
      render(<MaintenancePage />);
      expect(screen.getByTestId('job-items-details')).toHaveAttribute('data-job-status', status);
    },
  );
});
