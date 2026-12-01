import { describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { JobItemStatus, JobStatus, JobType } from '@/types';
import { useJobLabels } from './use-job-labels';

describe('useJobLabels', () => {
  it('labels known types and statuses from the catalog', () => {
    const { result } = renderHook(() => useJobLabels());
    expect(result.current.jobTypeLabel(JobType.METADATA_REFRESH)).toBe('Metadata Refresh');
    expect(result.current.jobStatusLabel(JobStatus.CANCELLED)).toBe('Cancelled');
    expect(result.current.jobItemStatusLabel(JobItemStatus.PENDING_REVIEW)).toBe('Pending Review');
  });

  it('shows a type or status the frontend does not know as its raw value, not a catalog key', () => {
    const { result } = renderHook(() => useJobLabels());
    expect(result.current.jobTypeLabel('future_kind' as JobType)).toBe('future_kind');
    expect(result.current.jobStatusLabel('paused' as JobStatus)).toBe('paused');
    expect(result.current.jobItemStatusLabel('deferred' as JobItemStatus)).toBe('deferred');
  });
});
