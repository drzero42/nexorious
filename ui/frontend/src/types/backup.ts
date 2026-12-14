/**
 * Backup/Restore types for admin backup functionality.
 */

// Enums matching backend
export type BackupSchedule = 'manual' | 'daily' | 'weekly';
export type RetentionMode = 'days' | 'count';
type BackupType = 'scheduled' | 'manual' | 'pre_restore' | 'pre_migration';

// Configuration
export interface BackupConfig {
  schedule: BackupSchedule;
  scheduleTime: string;
  scheduleDay: number | null;
  retentionMode: RetentionMode;
  retentionValue: number;
  updatedAt: string;
}

export interface BackupConfigBackend {
  schedule: BackupSchedule;
  schedule_time: string;
  schedule_day: number | null;
  retention_mode: RetentionMode;
  retention_value: number;
  updated_at: string;
}

export interface BackupConfigUpdateRequest {
  schedule?: BackupSchedule;
  schedule_time?: string;
  schedule_day?: number | null;
  retention_mode?: RetentionMode;
  retention_value?: number;
}

// Backup info
interface BackupStats {
  users: number;
  games: number;
  tags: number;
}

export interface BackupInfo {
  id: string;
  createdAt: string;
  backupType: BackupType;
  sizeBytes: number;
  stats: BackupStats;
}

export interface BackupInfoBackend {
  id: string;
  created_at: string;
  backup_type: BackupType;
  size_bytes: number;
  stats: BackupStats;
}

export interface BackupListResponse {
  backups: BackupInfoBackend[];
  total: number;
}

// Operations
export interface BackupCreateResponse {
  backup_id: string;
  message: string;
}

export interface BackupDeleteResponse {
  success: boolean;
  message: string;
}

// A restore that has started always ends with the server restarting; the
// response says so and names the instance that sent it.
export interface RestoreResponse {
  success: boolean;
  message: string;
  restarting: boolean;
  instance_id: string;
  backup_id?: string;
  pre_restore_backup_id?: string;
  migration_error?: string;
}
