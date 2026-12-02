/**
 * Types for background job management.
 * Jobs include sync, import, and export operations.
 */

import type { OwnershipStatus } from './game';

// ============================================================================
// Enums
// ============================================================================

export enum JobType {
  SYNC = 'sync',
  IMPORT = 'import',
  EXPORT = 'export',
  METADATA_REFRESH = 'metadata_refresh',
  STORE_LINK_REFRESH = 'store_link_refresh',
}

export enum JobSource {
  STEAM = 'steam',
  EPIC_GAMES_STORE = 'epic-games-store',
  PLAYSTATION_STORE = 'playstation-store',
  GOG = 'gog',
  HUMBLE_BUNDLE = 'humble-bundle',
  AMAZON_GAMES = 'amazon-games',
  MANUAL = 'manual',
  VGLIST = 'vglist',
  NEXORIOUS = 'nexorious',
  CSV = 'csv',
  SYSTEM = 'system',
}

export enum JobStatus {
  PENDING = 'pending',
  PROCESSING = 'processing',
  COMPLETED = 'completed',
  FAILED = 'failed',
  CANCELLED = 'cancelled',
}

export enum JobItemStatus {
  PENDING = 'pending',
  COMPLETED = 'completed',
  PENDING_REVIEW = 'pending_review',
  SKIPPED = 'skipped',
  FAILED = 'failed',
  CANCELLED = 'cancelled',
}

export type JobPriority = 'low' | 'normal' | 'high';

// ============================================================================
// Interfaces
// ============================================================================

/**
 * Progress counts by JobItem status.
 */
export interface JobProgress {
  pending: number;
  completed: number;
  pendingReview: number;
  skipped: number;
  failed: number;
  cancelled: number;
  done: number;
  total: number;
  percent: number;
}

export interface Job {
  id: string;
  userId: string;
  jobType: JobType;
  source: JobSource;
  status: JobStatus;
  priority: JobPriority;
  progress: JobProgress;
  totalItems: number;
  errorMessage: string | null;
  /** The failure's code in the `errors` catalog; null for a failure without one. */
  errorCode: string | null;
  errorParams: Record<string, unknown> | null;
  filePath: string | null;
  createdAt: string;
  startedAt: string | null;
  completedAt: string | null;
  isTerminal: boolean;
  durationSeconds: number | null;
}

export interface JobTypeStatus {
  isActive: boolean;
  activeJobId: string | null;
  lastCompletedJobId: string | null;
  lastCompletedAt: string | null;
}

export interface JobFilters {
  jobType?: JobType;
  source?: JobSource;
  status?: JobStatus;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
}

// Note: JobChildrenFilters removed - child jobs no longer supported

export interface JobListResponse {
  jobs: Job[];
  total: number;
  page: number;
  perPage: number;
  pages: number;
}

export interface JobItem {
  id: string;
  jobId: string;
  itemKey: string;
  sourceTitle: string;
  status: JobItemStatus;
  errorMessage: string | null;
  /** The failure's code in the `errors` catalog; null for a failure without one. */
  errorCode: string | null;
  errorParams: Record<string, unknown> | null;
  resultGameTitle: string | null;
  resultIgdbId: number | null;
  resultUserGameId: string | null;
  createdAt: string;
  processedAt: string | null;
  igdbCandidatesJson?: string; // Optional - present for PENDING_REVIEW items
  externalGameId: string | null;
}

export interface JobItemListResponse {
  items: JobItem[];
  total: number;
  page: number;
  pageSize: number;
  pages: number;
}

export interface JobCancelResponse {
  success: boolean;
  message: string;
  job: Job | null;
}

export interface JobDeleteResponse {
  success: boolean;
  message: string;
  deletedJobId: string;
}

export interface JobsSummary {
  runningCount: number;
  failedCount: number;
}

export interface PendingReviewCountResponse {
  pendingReviewCount: number;
  countsBySource: Record<string, number>;
}

export interface RetryFailedResponse {
  success: boolean;
  message: string;
  retriedCount: number;
}

export interface JobItemDetail extends JobItem {
  sourceMetadataJson: string;
  resultJson: string;
  igdbCandidatesJson: string;
  resolvedIgdbId: number | null;
  resolvedAt: string | null;
}

export interface SyncChangeItem {
  title: string;
  /**
   * The resulting library entry's user_game id, when the change produced one
   * (added, updated, status_changed, already_in_library). Null for skipped and
   * removed changes, and for legacy rows written before this was captured. When
   * present, Recent Activity renders the title as a link to /games/$id.
   */
  userGameId?: string | null;
  /** Ownership status before and after; a value this frontend doesn't know passes through. */
  oldStatus?: OwnershipStatus | string | null;
  newStatus?: OwnershipStatus | string | null;
}

export interface RecentJobDetail {
  id: string;
  jobType: JobType;
  source: JobSource;
  status: string;
  createdAt: string;
  completedAt: string | null;
  errorMessage: string | null;
  /** The failure's code in the `errors` catalog; null for a failure without one. */
  errorCode: string | null;
  errorParams: Record<string, unknown> | null;
  totalItems: number;
  completedCount: number;
  skippedCount: number;
  failedCount: number;
  progress: JobProgress;
  addedItems: SyncChangeItem[];
  updatedItems: SyncChangeItem[];
  removedItems: SyncChangeItem[];
  statusChangedItems: SyncChangeItem[];
  skippedItems: SyncChangeItem[];
  alreadyInLibraryItems: SyncChangeItem[];
}

export interface RecentJobsResponse {
  jobs: RecentJobDetail[];
}

// ============================================================================
// Helper Functions
// ============================================================================

/**
 * Get CSS classes for a job status badge.
 */
export function getJobStatusVariant(
  status: JobStatus,
): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (status) {
    case JobStatus.COMPLETED:
      return 'default';
    case JobStatus.PROCESSING:
      return 'secondary';
    case JobStatus.FAILED:
      return 'destructive';
    case JobStatus.PENDING:
    case JobStatus.CANCELLED:
    default:
      return 'outline';
  }
}

/**
 * Check if a job is currently in progress (not terminal).
 */
export function isJobInProgress(job: Job): boolean {
  return !job.isTerminal;
}

/**
 * Check if a job can be cancelled.
 * Jobs can be cancelled at any point before they reach a terminal state.
 */
export function canCancelJob(job: Job): boolean {
  return !job.isTerminal;
}

/**
 * Check if a job can be deleted.
 * Jobs can be deleted at any point (terminal or not).
 */
// eslint-disable-next-line @typescript-eslint/no-unused-vars
export function canDeleteJob(_job: Job): boolean {
  return true;
}

/**
 * Get CSS classes for a job item status badge.
 */
export function getJobItemStatusVariant(
  status: JobItemStatus,
): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (status) {
    case JobItemStatus.COMPLETED:
      return 'default';
    case JobItemStatus.FAILED:
      return 'destructive';
    case JobItemStatus.PENDING_REVIEW:
      return 'secondary';
    default:
      return 'outline';
  }
}
