// Game hooks
export {
  gameKeys,
  useUserGames,
  useUserGame,
  useUserGameIds,
  useFilterOptions,
  useSearchIGDB,
  useCollectionStats,
  useCreateUserGame,
  useUpdateUserGame,
  useDeleteUserGame,
  useImportFromIGDB,
  useBulkUpdateUserGames,
  useBulkDeleteUserGames,
  useAddPlatformToUserGame,
  useUpdatePlatformAssociation,
  useRemovePlatformFromUserGame,
  useMoveToLibrary,
  useSetCustomCover,
  useRemoveCustomCover,
  useUserGameDlc,
  useUserGameVersions,
  useIGDBDlc,
} from './use-games';

// Platform hooks
export {
  platformKeys,
  storefrontKeys,
  useAllPlatforms,
  useChoosePlatforms,
  useAllStorefronts,
  useStorefront,
} from './use-platforms';

export { useJobSourceLabel } from './use-job-source-label';

// Tag hooks
export {
  tagKeys,
  useAllTags,
  useCreateTag,
  useUpdateTag,
  useDeleteTag,
  useReplaceUserGameTags,
} from './use-tags';

// Sync hooks
export {
  syncKeys,
  useSyncConfigs,
  useSyncConfig,
  useSyncStatus,
  useSyncStatusRefreshingOnEnd,
  useUpdateSyncConfig,
  useTriggerSync,
  useHandOverBattleNet,
  useConnection,
  useConnectSteam,
  useAddSteamStoreSignIn,
  useRemoveSteamStoreSignIn,
  useConnectPlaystationStore,
  useConnectEpicGamesStore,
  useConnectGOG,
  useConnectHumble,
  useStartAmazonGamesLogin,
  useConnectAmazonGames,
  useStartItchIOLogin,
  useConnectItchIO,
  useStartMicrosoftStoreLogin,
  useConnectMicrosoftStore,
  useStartNintendoEShopLogin,
  useConnectNintendoEShop,
  useDisconnect,
  useResetSyncData,
} from './use-sync';

// Import/Export hooks
export {
  importExportKeys,
  useImportNexorious,
  useImportSources,
  useImportSource,
  useInspectCsv,
  useImportCsv,
  useExportCollection,
  useDownloadExport,
} from './use-import-export';

// Admin hooks
export {
  adminKeys,
  useAdminStatistics,
  useAdminUsers,
  useAdminUser,
  useUserDeletionImpact,
  useCreateAdminUser,
  useUpdateAdminUser,
  useResetUserPassword,
  useResetUserTwoFactor,
  useDeleteAdminUser,
} from './use-admin';

// Health hooks
export { useHealthStatus } from './use-health-status';
export type { HealthStatus } from './use-health-status';

// Jobs hooks
export {
  jobsKeys,
  useJob,
  useJobItems,
  markJobTypeActive,
  useCancelJob,
  usePendingReviewCount,
  useRecentJobs,
  useRetryFailedItems,
  useRetryJobItem,
  useResolveJobItem,
  useSkipJobItem,
} from './use-jobs';

// Job completion effect hook
export { useJobCompletionEffect } from './use-job-completion-effect';
export { useJobEndedWatch } from './use-job-ended-watch';
export { useDisplayedJob } from './use-displayed-job';
export type { FollowedKind } from './use-displayed-job';
export { markJobEnded, clearLibraryViews } from './stale-views';

// Version hooks
export { useVersion } from './use-version';
export type { VersionInfo } from './use-version';

// API key hooks
export { apiKeysKeys, useApiKeys, useCreateApiKey, useRevokeApiKey } from './use-api-keys';

// Two-factor sign-in hooks
export { useTwoFactorStatus, useConfirmTwoFactor, useDisableTwoFactor } from './use-two-factor';

// Settings hooks
export { useSettings, useUpdateSettings } from './use-settings';

// Date format hook
export { useDateFormat } from './use-date-format';

// Theme preference hook
export { useThemePreference } from './use-theme-preference';

// Responsive / media-query hook
export { useMediaQuery } from './use-media-query';

// Docs hooks

// Changelog hooks
export { useChangelogUnseen, useChangelogContent, changelogKeys } from './use-changelog';

// Pool hooks
export {
  poolKeys,
  usePools,
  usePool,
  usePoolSuggestions,
  useGamePoolMemberships,
  useCreatePool,
  useUpdatePool,
  useDeletePool,
  useReorderPools,
  useAddPoolGame,
  useBulkAddPoolGames,
  useRemovePoolGame,
  useSetQueue,
} from './use-pools';

// Library Health (smells) hooks
export {
  smellKeys,
  useSmellSummary,
  useSmellItems,
  useIgnoredItems,
  useApplySmell,
  useApplyAllSmell,
  useIgnoreSmell,
  useRestoreSmell,
} from './use-library-health';

export { useHoursSynced } from './use-hours-synced';
