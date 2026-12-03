import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { i18n } from '@/i18n';
import { JobType, JobSource, JobStatus } from '@/types';
import { ImportExportPage } from './import-export';

// Mutable holder for the active job the mocked hooks return (vi.mock is hoisted).
const h = vi.hoisted(() => ({
  job: undefined as unknown,
  // Whether an import is running; the import and export buttons are disabled then.
  active: true,
  importNexorious: vi.fn(),
  exportCollection: vi.fn(),
  retryFailedItems: vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

vi.mock('@tanstack/react-router', () => ({
  createFileRoute: () => () => ({}),
  Link: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
}));

vi.mock('@tanstack/react-query', () => ({
  useQueryClient: () => ({ invalidateQueries: vi.fn(), setQueryData: vi.fn() }),
}));

// Stub the CSV mapping dialog; its internals are tested separately.
vi.mock('@/components/import/csv-mapping-dialog', () => ({
  CsvMappingDialog: () => null,
}));

// Stub the heavy job components; the review surface is a marker we assert on.
vi.mock('@/components/jobs', () => ({
  JobProgressCard: () => <div data-testid="job-progress-card" />,
  RecentActivity: () => <div data-testid="recent-activity" />,
  JobItemsDetails: () => <div data-testid="import-review" />,
}));

vi.mock('@/hooks', () => ({
  useImportNexorious: () => ({ mutateAsync: h.importNexorious }),
  useImportSource: () => ({ mutateAsync: vi.fn() }),
  useInspectCsv: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useImportCsv: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useImportSources: () => ({
    data: [
      {
        slug: 'vglist',
        display_name: 'vglist',
        description: 'desc',
        features: [],
        accept: ['.json'],
      },
      {
        slug: 'newsource',
        display_name: 'New Source',
        description: 'Server blurb',
        features: ['Server feature'],
        accept: ['.zip'],
      },
    ],
  }),
  useExportCollection: () => ({ mutateAsync: h.exportCollection }),
  useJob: (id?: string) => ({ data: id === 'job1' ? h.job : undefined }),
  useJobTypeStatus: (type: JobType) => ({
    data:
      type === JobType.IMPORT && h.active
        ? { isActive: true, activeJobId: 'job1', lastCompletedJobId: null, lastCompletedAt: null }
        : undefined,
  }),
  useJobCompletionEffect: () => {},
  useCancelJob: () => ({ mutate: vi.fn(), isPending: false }),
  useDownloadExport: () => ({ mutate: vi.fn(), isPending: false }),
  useRetryFailedItems: () => ({ mutateAsync: h.retryFailedItems, isPending: false }),
  jobsKeys: {
    lists: () => ['lists'],
    recents: () => ['recents'],
    typeStatus: (t: JobType) => ['typeStatus', t],
  },
}));

function makeJob(source: JobSource) {
  return {
    id: 'job1',
    userId: 'u',
    jobType: JobType.IMPORT,
    source,
    status: JobStatus.PROCESSING,
    priority: 'high',
    progress: { pending: 5, completed: 10, pendingReview: 3, skipped: 0, failed: 0 },
    totalItems: 18,
    errorMessage: null,
    filePath: null,
    createdAt: '2026-06-05T00:00:00Z',
    startedAt: '2026-06-05T00:00:00Z',
    completedAt: null,
    isTerminal: false,
    durationSeconds: null,
  };
}

function makeTerminalJob(opts: { jobType?: JobType; status: JobStatus; failed?: number }) {
  return {
    id: 'job1',
    userId: 'u',
    jobType: opts.jobType ?? JobType.IMPORT,
    source: JobSource.NEXORIOUS,
    status: opts.status,
    priority: 'high',
    progress: {
      pending: 0,
      completed: 10,
      pendingReview: 0,
      skipped: 0,
      failed: opts.failed ?? 0,
    },
    totalItems: 10,
    errorMessage: null,
    filePath: null,
    createdAt: '2026-06-05T00:00:00Z',
    startedAt: '2026-06-05T00:00:00Z',
    completedAt: '2026-06-05T00:01:00Z',
    isTerminal: true,
    durationSeconds: 60,
  };
}

describe('ImportExportPage review surface', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders the per-item review surface for an active vglist import', () => {
    h.job = makeJob(JobSource.VGLIST);
    render(<ImportExportPage />);
    expect(screen.getByTestId('import-review')).toBeInTheDocument();
  });

  it('does not render the review surface for an active Nexorious import', () => {
    h.job = makeJob(JobSource.NEXORIOUS);
    render(<ImportExportPage />);
    expect(screen.queryByTestId('import-review')).not.toBeInTheDocument();
  });

  it('renders the per-item review surface for an active CSV import', () => {
    h.job = makeJob(JobSource.CSV);
    render(<ImportExportPage />);
    expect(screen.getByTestId('import-review')).toBeInTheDocument();
  });
});

describe('ImportExportPage CSV import card', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders the CSV import card', async () => {
    h.job = undefined;
    render(<ImportExportPage />);
    expect(await screen.findByRole('heading', { name: 'CSV' })).toBeInTheDocument();
  });
});

describe('ImportExportPage auto-dismiss on clean completion', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('hides the progress box when an import completes cleanly', () => {
    h.job = makeTerminalJob({ status: JobStatus.COMPLETED, failed: 0 });
    render(<ImportExportPage />);
    expect(screen.queryByTestId('job-progress-card')).not.toBeInTheDocument();
  });

  it('keeps the progress box and its Download button when an export completes cleanly', () => {
    h.job = makeTerminalJob({ jobType: JobType.EXPORT, status: JobStatus.COMPLETED, failed: 0 });
    render(<ImportExportPage />);
    expect(screen.getByTestId('job-progress-card')).toBeInTheDocument();
    expect(screen.getByText('Download Export')).toBeInTheDocument();
  });

  it('keeps the progress box and Retry Failed when a completed job has failed items', () => {
    h.job = makeTerminalJob({ status: JobStatus.COMPLETED, failed: 2 });
    render(<ImportExportPage />);
    expect(screen.getByTestId('job-progress-card')).toBeInTheDocument();
    expect(screen.getByText('Retry Failed')).toBeInTheDocument();
  });

  // A failed or cancelled Job is never reopened: the server refuses a retry
  // with 409, so the page does not offer one.
  it.each([JobStatus.FAILED, JobStatus.CANCELLED])(
    'offers no Retry Failed for a %s job with failed items',
    (status) => {
      h.job = makeTerminalJob({ status, failed: 2 });
      render(<ImportExportPage />);
      expect(screen.queryByText('Retry Failed')).not.toBeInTheDocument();
    },
  );

  it('keeps the progress box when a job is cancelled', () => {
    h.job = makeTerminalJob({ status: JobStatus.CANCELLED, failed: 0 });
    render(<ImportExportPage />);
    expect(screen.getByTestId('job-progress-card')).toBeInTheDocument();
    expect(screen.getByText('Start New')).toBeInTheDocument();
  });

  it('keeps the progress box for a terminal failed job', () => {
    h.job = makeTerminalJob({ status: JobStatus.FAILED, failed: 0 });
    render(<ImportExportPage />);
    expect(screen.getByTestId('job-progress-card')).toBeInTheDocument();
  });
});

// The registry sends each source's text in English for other clients; the
// page translates it by slug and falls back to the server's text.
describe('ImportExportPage registry source cards', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    h.job = undefined;
    h.active = false;
  });

  it("shows a known source's text in the interface language", async () => {
    try {
      await act(() => i18n.changeLanguage('es'));
      render(<ImportExportPage />);
      expect(
        screen.getByText(/^Migra una exportación de biblioteca de vglist/),
      ).toBeInTheDocument();
      expect(screen.getByText(/^Conserva valoración, estado/)).toBeInTheDocument();
      expect(screen.queryByText('desc')).not.toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage('en'));
    }
  });

  it("shows the server's text for a source with no translation", () => {
    render(<ImportExportPage />);
    expect(screen.getByText('Server blurb')).toBeInTheDocument();
    expect(screen.getByText('Server feature')).toBeInTheDocument();
  });
});

// The server's message is English for other clients; the page says what
// happened in its own words, with the count from the response.
describe('ImportExportPage success toasts', () => {
  const SERVER_TEXT = 'server-written sentence';

  beforeEach(() => {
    vi.clearAllMocks();
    h.job = undefined;
    h.active = false;
  });

  it('says how many games an import started with', async () => {
    h.importNexorious.mockResolvedValue({
      job_id: 'job1',
      source: 'nexorious',
      status: 'processing',
      message: SERVER_TEXT,
      total_items: 7,
    });
    const { container } = render(<ImportExportPage />);
    const input = container.querySelector<HTMLInputElement>(
      'input[accept=".json,application/json"]',
    );
    await userEvent.upload(input!, new File(['{}'], 'export.json', { type: 'application/json' }));

    await vi.waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith('Import started with 7 games'),
    );
  });

  it('says how many games an export started with', async () => {
    h.exportCollection.mockResolvedValue({
      job_id: 'job2',
      status: 'processing',
      message: SERVER_TEXT,
      estimated_items: 1,
    });
    render(<ImportExportPage />);
    await userEvent.click(screen.getByRole('button', { name: 'Export JSON' }));

    await vi.waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith('Export started with 1 game'),
    );
  });

  it.each([
    [2, 'Retrying 2 failed items'],
    [0, 'No failed items to retry'],
  ])('says what a retry of %i items did', async (count, text) => {
    h.active = true;
    h.job = makeTerminalJob({ status: JobStatus.COMPLETED, failed: 2 });
    h.retryFailedItems.mockResolvedValue({
      success: true,
      message: SERVER_TEXT,
      retriedCount: count,
    });
    render(<ImportExportPage />);
    await userEvent.click(screen.getByText('Retry Failed'));

    await vi.waitFor(() => expect(toast.success).toHaveBeenCalledWith(text));
  });
});
