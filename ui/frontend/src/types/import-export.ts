/**
 * Types for import/export functionality.
 */

export interface ImportSourceInfo {
  slug: string;
  display_name: string;
  description: string;
  features: string[];
  accept: string[];
}

export enum ExportFormat {
  JSON = 'json',
  CSV = 'csv',
}

export interface ImportJobCreatedResponse {
  job_id: string;
  source: string;
  status: string;
  message: string;
  total_items: number | null;
}

export interface ExportJobCreatedResponse {
  job_id: string;
  status: string;
  message: string;
  estimated_items: number;
}

interface CsvColumnInfo {
  name: string;
  distinct_values: string[];
  distinct_truncated: boolean;
}

export interface CsvPresetInfo {
  slug: string;
  name: string;
}

export interface CsvInspectResponse {
  headers: string[];
  row_count: number;
  columns: CsvColumnInfo[];
  suggested_mapping?: CsvMapping;
  presets?: CsvPresetInfo[];
  detected?: CsvPresetInfo | null;
}

export interface CsvMapping {
  columns: {
    title: string;
    igdb_id: string;
    platform: string;
    storefront: string;
    rating: string;
    notes: string;
    acquired_date: string;
    hours_played: string;
    tags: string;
    loved: string;
  };
  status: {
    column: string;
    value_map: Record<string, string>;
  };
  rating_scale: number;
  merge_by_title: boolean;
}
