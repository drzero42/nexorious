// Package apierror is the one place an API error's code is written: each
// Code, with its HTTP status and English message, is declared in this
// package, and New is the one way a handler returns a coded error.
//
// A coded error answers with its English message where the API has always
// put it, plus "code" and, when it has any, "params". The SPA shows the text
// its catalogs hold for the code (ui/frontend/src/i18n/locales/<lang>/errors.json)
// and falls back to the English message for a code it does not know.
// Other clients (nexctl, MCP) read the message and ignore the rest.
//
// The response uses one of the API's two shapes: {"message": …} by default,
// the shape of an echo.HTTPError, or {"error": …} when the error is made with
// InErrorField, for the routes that have always answered that way.
//
// The generic messages ("unauthorized", "not found", "internal server
// error", …) are written only here: guard_test.go fails on one as a string
// literal in non-test Go outside this package, so a handler cannot answer
// with one and leave out its code. A Code is declared only with define, in
// this package's non-test code, so a test cannot add one to Codes.
//
// This package imports nothing of the app's, so the modules that own rules
// (internal/usergame, internal/storefront, internal/backup) can name the
// codes of their own errors without importing internal/api. Such an error
// wraps the module's sentinel (Wrap), or is carried by the module's error
// type, and the handler answers with it as it is, found with errors.As, never
// by its text.
package apierror

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// Code is one kind of API error: the stable id the SPA looks up, the HTTP
// status it answers with and its English message. The message may hold
// {{name}} placeholders, filled from the error's params the way the SPA's
// catalogs fill them.
type Code struct {
	id      string
	status  int
	message string
}

// ID is the code as the response carries it.
func (c Code) ID() string { return c.id }

// Status is the HTTP status an error with this code answers with.
func (c Code) Status() int { return c.status }

var registry []Code

// define declares a Code. Several Codes may share an id when the same error
// has always been worded differently on different routes: the SPA shows one
// text for them, other clients keep seeing the wording they saw.
func define(id string, status int, message string) Code {
	c := Code{id: id, status: status, message: message}
	registry = append(registry, c)
	return c
}

// The generic errors.
var (
	Unauthorized       = define("unauthorized", http.StatusUnauthorized, "unauthorized")
	Forbidden          = define("forbidden", http.StatusForbidden, "admin access required")
	NotFound           = define("not_found", http.StatusNotFound, "not found")
	InvalidBody        = define("invalid_body", http.StatusBadRequest, "invalid body")
	InvalidRequestBody = define("invalid_body", http.StatusBadRequest, "invalid request body")
	InvalidJSONBody    = define("invalid_body", http.StatusBadRequest, "invalid JSON body")
	RequestTooLarge    = define("request_too_large", http.StatusRequestEntityTooLarge, "request body exceeds {{size}} limit")
	UploadTimeout      = define("upload_timeout", http.StatusRequestTimeout, "the upload took too long")
	InternalError      = define("internal_error", http.StatusInternalServerError, "internal server error")
	DatabaseError      = define("database_error", http.StatusInternalServerError, "database error")
)

// Sign-in, profile and API keys.
var (
	InvalidCredentials   = define("invalid_credentials", http.StatusUnauthorized, "incorrect username or password")
	AccountDisabled      = define("account_disabled", http.StatusUnauthorized, "user account is disabled")
	TooManyLoginAttempts = define("too_many_login_attempts", http.StatusTooManyRequests, "too many failed logins; try again in {{minutes}} minutes")
	// The two-factor code errors. A wrong code answers 401 at sign-in and 400 in
	// the settings, where a 401 would mean the session is gone.
	SignInCodeIncorrect      = define("two_factor_code_incorrect", http.StatusUnauthorized, "incorrect code")
	TwoFactorCodeIncorrect   = define("two_factor_code_incorrect", http.StatusBadRequest, "the code is incorrect")
	TooManyWrongCodes        = define("too_many_wrong_codes", http.StatusTooManyRequests, "too many wrong codes; try again in {{minutes}} minutes")
	PendingLoginExpired      = define("pending_login_expired", http.StatusUnauthorized, "the sign-in has expired; start again with your password")
	TwoFactorAlreadyOn       = define("two_factor_already_on", http.StatusConflict, "two-factor sign-in is already on")
	TwoFactorNotOn           = define("two_factor_not_on", http.StatusConflict, "two-factor sign-in is not on")
	TwoFactorNoSetup         = define("two_factor_no_setup", http.StatusConflict, "no two-factor sign-in setup to confirm; start again")
	CurrentPasswordRequired  = define("current_password_required", http.StatusBadRequest, "current password is required")
	CurrentPasswordIncorrect = define("current_password_incorrect", http.StatusBadRequest, "current password is incorrect")
	PasswordLength           = define("password_length", http.StatusBadRequest, "new password must be at least {{min}} characters and at most {{max}} bytes")
	PasswordUnchanged        = define("password_unchanged", http.StatusBadRequest, "new password must be different from current password")
	UsernameLength           = define("username_length", http.StatusBadRequest, "username must be between {{min}} and {{max}} bytes; accented and non-Latin characters count as more than one")
	UsernameUnchanged        = define("username_unchanged", http.StatusBadRequest, "new username must be different from current username")
	UsernameTaken            = define("username_taken", http.StatusBadRequest, "username already taken")
	SessionNotFound          = define("not_found", http.StatusNotFound, "session not found")
	APIKeyNotFound           = define("not_found", http.StatusNotFound, "api key not found")
	SessionUserGone          = define("unauthorized", http.StatusUnauthorized, "user not found")
)

// Names of pools, tags, notification channels and API keys.
var (
	NameRequired = define("name_required", http.StatusBadRequest, "name is required")
	NameTooLong  = define("name_too_long", http.StatusBadRequest, "name must be {{max}} characters or less")
)

// Games, platforms, pools, tags and library health. The errors of
// internal/usergame's rules are made there, with these codes.
var (
	UserGameNotFound         = define("not_found", http.StatusNotFound, "user game not found")
	UserGameRefNotFound      = define("not_found", http.StatusBadRequest, "user_game not found")
	GameNotFound             = define("not_found", http.StatusBadRequest, "game not found")
	CatalogGameNotFound      = define("not_found", http.StatusNotFound, "Game not found")
	PoolNotFound             = define("not_found", http.StatusNotFound, "pool not found")
	PlatformNotFound         = define("not_found", http.StatusNotFound, "platform not found")
	CopyNotFound             = define("not_found", http.StatusNotFound, "copy not found")
	StorefrontNotFound       = define("not_found", http.StatusNotFound, "storefront not found")
	GameInCollection         = define("game_in_collection", http.StatusConflict, "game already in collection")
	PlatformExists           = define("platform_exists", http.StatusConflict, "platform already exists")
	PlatformStorefrontExists = define("platform_exists", http.StatusConflict, "platform/storefront combination already exists")
	PlatformRequired         = define("platform_required", http.StatusUnprocessableEntity, "platform is required")
	AtLeastOnePlatform       = define("platform_required", http.StatusUnprocessableEntity, "at least one platform is required")
	UnknownPlatform          = define("unknown_platform", http.StatusUnprocessableEntity, "invalid platform {{platform}}: not a known platform slug")
	UnknownStorefront        = define("unknown_storefront", http.StatusUnprocessableEntity, "invalid storefront {{storefront}}: not a known storefront slug")
	NotOnWishlist            = define("not_on_wishlist", http.StatusUnprocessableEntity, "user game is not on the wishlist")
	TagNameRequired          = define("name_required", http.StatusBadRequest, "tag name cannot be empty")
	TagNameTooLong           = define("name_too_long", http.StatusBadRequest, "tag name must be {{max}} characters or less")
	PoolNameTaken            = define("name_taken", http.StatusConflict, "pool name already exists")
	TagNameTaken             = define("name_taken", http.StatusConflict, "tag name already exists")
	// InvalidAchievementFilter is an achievement filter internal/filter
	// refused, from the games list or a pool card; param names it.
	InvalidAchievementFilter = define("invalid_achievement_filter", http.StatusBadRequest, "invalid {{param}}: achievement filters take has_achievements=true, whole numbers of missing achievements from 0, percentages from 0 to 100, and a min no higher than its max")
	TooManyGames             = define("too_many_games", http.StatusBadRequest, "too many user_game_ids (max {{max}})")
	TooManyExternalGameIDs   = define("too_many_games", http.StatusBadRequest, "too many ids (max {{max}})")
	InvalidSearchShow        = define("invalid_search_show", http.StatusBadRequest, "show must be 'games', 'dlc' or 'all'")
	IGDBGameNotFound         = define("igdb_game_not_found", http.StatusNotFound, "Game not found in IGDB")
	IGDBNotConfigured        = define("igdb_not_configured", http.StatusServiceUnavailable, "IGDB credentials not configured")
	IGDBAuthFailed           = define("igdb_auth_failed", http.StatusServiceUnavailable, "IGDB authentication failed")
	IGDBError                = define("igdb_error", http.StatusBadGateway, "IGDB API error: {{error}}")
)

// Custom covers, refused by internal/customcover.
var (
	UnsupportedCoverImage = define("unsupported_cover_image", http.StatusBadRequest, "a cover must be a JPEG, PNG or WebP image")
	AnimatedCoverImage    = define("animated_cover_image", http.StatusBadRequest, "animated images are not supported; a cover must be a still JPEG, PNG or WebP image")
	UnreadableCoverImage  = define("unreadable_cover_image", http.StatusBadRequest, "the image could not be read; it may be damaged")
	CoverImageDimensions  = define("cover_image_dimensions", http.StatusBadRequest, "the image has too many pixels; a cover may be at most {{side}} pixels on a side and {{megapixels}} megapixels in all")
	CoverFileRequired     = define("cover_file_required", http.StatusBadRequest, "send the image as the form field \"file\"")
	CoverLinkInvalid      = define("cover_link_invalid", http.StatusForbidden, "the upload link is not valid or has expired; ask for a new one")
	CustomCoverNotFound   = define("not_found", http.StatusNotFound, "the game has no custom cover")
)

// Sync and storefront connections. The reasons a pasted GOG or Amazon
// sign-in address is refused are made in internal/storefront, with these
// codes.
var (
	SyncInProgress               = define("sync_in_progress", http.StatusConflict, "sync already in progress")
	StorefrontNotConnected       = define("storefront_not_connected", http.StatusConflict, "connect this storefront before syncing it")
	StorefrontHandedOver         = define("storefront_handed_over", http.StatusConflict, "this storefront has no connection: it syncs only from a library your browser hands over, and never by itself")
	BattleNetGamesAndSubsInvalid = define("battle_net_games_and_subs_invalid", http.StatusBadRequest, "the first text is not Battle.net's games-and-subs page; a sign-in page or a text that was cut off is not accepted")
	BattleNetClassicGamesInvalid = define("battle_net_classic_games_invalid", http.StatusBadRequest, "the second text is not Battle.net's classic-games page; a sign-in page or a text that was cut off is not accepted")
	BattleNetNothingHandedOver   = define("battle_net_nothing_handed_over", http.StatusBadRequest, "paste the text of at least one of the two Battle.net pages")
	InvalidSteamID               = define("invalid_steam_id", http.StatusBadRequest, "Steam profile not found")
	InvalidSteamAPIKey           = define("invalid_steam_api_key", http.StatusBadRequest, "Steam did not accept that Web API key")
	InvalidSteamStoreSignIn      = define("invalid_steam_store_sign_in", http.StatusBadRequest, "Steam did not accept that store sign-in")
	SteamStoreSignInOtherAccount = define("steam_store_sign_in_other_account", http.StatusBadRequest, "the store sign-in belongs to another Steam account")
	SteamPrivateProfile          = define("steam_private_profile", http.StatusBadRequest, "the Steam profile or its game details are private")
	SteamRateLimited             = define("steam_rate_limited", http.StatusBadGateway, "Steam is rate limiting requests; try again in a few minutes")
	SteamUnreachable             = define("steam_unreachable", http.StatusBadGateway, "could not reach Steam")
	SyncStillWorking             = define("sync_still_working", http.StatusConflict, "a sync is still working on this game")
	GameChanged                  = define("game_changed", http.StatusConflict, "the game changed while it was being updated; try again")
	NPSSOTokenLength             = define("npsso_token_length", http.StatusBadRequest, "npsso_token must be exactly {{length}} characters")
	InvalidNPSSOToken            = define("invalid_npsso_token", http.StatusBadRequest, "invalid_npsso_token")
	SessionCookieRequired        = define("session_cookie_required", http.StatusBadRequest, "session_cookie is required")
	InvalidSessionCookie         = define("invalid_session_cookie", http.StatusBadRequest, "invalid_session_cookie")
	SessionCookieFormat          = define("session_cookie_format", http.StatusBadRequest, "session_cookie must be the ory_session_ cookie as name=value")
	HumbleUnreachable            = define("humble_unreachable", http.StatusBadGateway, "could not reach Humble Bundle")
	AuthCodeRequired             = define("auth_code_required", http.StatusBadRequest, "auth_code is required")
	EpicSignInFailed             = define("epic_sign_in_failed", http.StatusBadRequest, "epic auth failed")
	EpicSignInBroken             = define("epic_sign_in_broken", http.StatusInternalServerError, "Epic sign-in failed on the server; see the server log")
	GOGSignInFailed              = define("gog_sign_in_failed", http.StatusBadRequest, "gog auth failed")
	GOGNotALoginURL              = define("gog_not_a_login_url", http.StatusBadRequest, "that doesn't look like a GOG login URL — paste the URL you were redirected to, or just the code")
	GOGNoCodeInURL               = define("gog_no_code_in_url", http.StatusBadRequest, "couldn't find an authorization code in that URL — make sure you copied the full URL after logging in")
	AmazonStartBroken            = define("amazon_start_broken", http.StatusInternalServerError, "could not start an Amazon sign-in")
	AmazonAddressMissing         = define("amazon_address_missing", http.StatusBadRequest, "paste the address Amazon took you to after signing in")
	AmazonNoCodeInAddress        = define("amazon_no_code_in_address", http.StatusBadRequest, "that address has no sign-in code: copy the full address from the browser's address bar after signing in to Amazon")
	AmazonAttemptUnusable        = define("amazon_attempt_unusable", http.StatusConflict, "this Amazon sign-in has expired or cannot be finished here; start again")
	AmazonSignInRejected         = define("amazon_sign_in_rejected", http.StatusBadRequest, "Amazon did not accept that sign-in; start again and paste the address you land on")
	AmazonUnreachable            = define("amazon_unreachable", http.StatusBadGateway, "could not reach Amazon")
	ItchIOStartBroken            = define("itch_io_start_broken", http.StatusInternalServerError, "could not start an itch.io sign-in")
	ItchIOAttemptUnusable        = define("itch_io_attempt_unusable", http.StatusConflict, "this itch.io sign-in has expired or cannot be finished here; start again")
	ItchIOCodeRejected           = define("itch_io_code_rejected", http.StatusBadRequest, "itch.io did not accept that code; start again and paste the new code itch.io shows")
	ItchIOUnreachable            = define("itch_io_unreachable", http.StatusBadGateway, "could not reach itch.io")

	MicrosoftStoreStartBroken     = define("microsoft_store_start_broken", http.StatusInternalServerError, "could not start a Microsoft sign-in")
	MicrosoftStoreAttemptUnusable = define("microsoft_store_attempt_unusable", http.StatusConflict, "this Microsoft sign-in has expired or cannot be finished here; start again")
	MicrosoftStoreDeclined        = define("microsoft_store_declined", http.StatusBadRequest, "the sign-in was declined at Microsoft; start again")
	MicrosoftStoreNoXboxProfile   = define("microsoft_store_no_xbox_profile", http.StatusBadRequest, "this Microsoft account has no Xbox profile; sign in at xbox.com once to create one, then start again")
	MicrosoftStoreUnreachable     = define("microsoft_store_unreachable", http.StatusBadGateway, "could not reach Microsoft")

	NintendoEShopStartBroken     = define("nintendo_eshop_start_broken", http.StatusInternalServerError, "could not start a Nintendo sign-in")
	NintendoEShopLinkRequired    = define("nintendo_eshop_link_required", http.StatusBadRequest, "paste the link of the \"Select this person\" button")
	NintendoEShopNotASignInLink  = define("nintendo_eshop_not_a_sign_in_link", http.StatusBadRequest, "that is not the link of the \"Select this person\" button: right-click the button, copy its link and paste it")
	NintendoEShopAttemptUnusable = define("nintendo_eshop_attempt_unusable", http.StatusConflict, "this Nintendo sign-in has expired or cannot be finished here; start again")
	NintendoEShopLinkRejected    = define("nintendo_eshop_link_rejected", http.StatusBadRequest, "Nintendo did not accept that link; start again and copy the new link")
	NintendoEShopUnreachable     = define("nintendo_eshop_unreachable", http.StatusBadGateway, "could not reach Nintendo")
)

// Import, export and jobs.
var (
	FileTooLarge          = define("file_too_large", http.StatusRequestEntityTooLarge, "file exceeds {{size}} limit")
	IGDBNeededForImport   = define("igdb_needed_for_import", http.StatusBadRequest, "IGDB must be configured to import a {{source}} collection")
	FileNotJSON           = define("file_not_json", http.StatusBadRequest, "invalid JSON")
	UnsupportedImportFile = define("unsupported_import_file", http.StatusBadRequest, "Unsupported import file. Only Nexorious library format versions 2.0 and 2.1 are supported.")
	UnsupportedLegacyFile = define("unsupported_legacy_export", http.StatusBadRequest, "Unsupported legacy export (version {{version}}). Only Nexorious library format versions 2.0 and 2.1 are supported.")
	NoGamesArray          = define("no_games_in_file", http.StatusBadRequest, "games array is missing or empty")
	NoUsableGames         = define("no_usable_games", http.StatusBadRequest, "the file has no usable game records")
	NoGamesInFile         = define("no_games_in_file", http.StatusBadRequest, "no games found in file")
	ImportInProgress      = define("import_in_progress", http.StatusConflict, "an active {{source}} import is already in progress")
	// NexoriousImportBusy keeps the lower-case source its English has always
	// had; the handler still passes the source as a param for the catalogs.
	NexoriousImportBusy    = define("import_in_progress", http.StatusConflict, "an active nexorious import is already in progress")
	NotAnExport            = define("not_an_export", http.StatusBadRequest, "not a {{source}} export")
	FileParseFailed        = define("file_parse_failed", http.StatusBadRequest, "failed to parse file: {{error}}")
	CSVParseFailed         = define("csv_parse_failed", http.StatusBadRequest, "failed to parse CSV: {{error}}")
	CSVEmpty               = define("csv_empty", http.StatusBadRequest, "could not read CSV header")
	CSVTitleColumnRequired = define("csv_title_column_required", http.StatusBadRequest, "a title column is required")
	CSVRatingScale         = define("csv_rating_scale", http.StatusBadRequest, "rating scale must be 5, 10, or 100")
	CSVNoTitleDetected     = define("csv_no_title_detected", http.StatusBadRequest, "could not auto-detect a column mapping: no title column found. Inspect the file and choose a preset or map the columns explicitly")
	CSVFormatMismatch      = define("csv_format_mismatch", http.StatusBadRequest, "this file does not match the selected format")
	NoGamesToExport        = define("no_games_to_export", http.StatusBadRequest, "no games to export")
	JobNotFound            = define("not_found", http.StatusNotFound, "job not found")
	ExportFileGone         = define("export_file_gone", http.StatusGone, "export file no longer available")
	ExportFileExpired      = define("export_file_expired", http.StatusGone, "export file has expired")
	JobFinished            = define("job_finished", http.StatusConflict, "job is already terminal")
	JobNotRetryable        = define("job_not_retryable", http.StatusConflict, "only failed items of an active or completed job can be retried")
	JobAlreadyRunning      = define("job_already_running", http.StatusConflict, "an equivalent job is already running")
	JobActive              = define("job_active", http.StatusConflict, "cannot delete an active job")
	ItemNotRetryable       = define("item_not_retryable", http.StatusConflict, "item is not failed, or its job is failed or cancelled")
	ItemNotInReview        = define("item_not_in_review", http.StatusConflict, "item is not pending review")
)

// Price tracking.
var (
	PriceTrackingOff  = define("price_tracking_off", http.StatusConflict, "price tracking is switched off on this server")
	GameNotTracked    = define("game_not_tracked", http.StatusConflict, "the game's price is not tracked")
	SellerUnavailable = define("seller_unavailable", http.StatusBadGateway, "the store did not answer; try again in a while")
)

// Admin: users, backups, notifications and help.
var (
	UsernameRequired        = define("username_required", http.StatusBadRequest, "username is required")
	PasswordRequired        = define("password_required", http.StatusBadRequest, "password is required")
	NewPasswordRequired     = define("password_required", http.StatusBadRequest, "new password is required")
	PasswordTooShort        = define("password_too_short", http.StatusBadRequest, "password must be at least {{min}} characters")
	NewPasswordTooShort     = define("password_too_short", http.StatusBadRequest, "new password must be at least {{min}} characters")
	PasswordTooLong         = define("password_too_long", http.StatusBadRequest, "password must be at most {{max}} bytes; accented and non-Latin characters count as more than one")
	NewPasswordTooLong      = define("password_too_long", http.StatusBadRequest, "new password must be at most {{max}} bytes; accented and non-Latin characters count as more than one")
	UserNotFound            = define("not_found", http.StatusNotFound, "user not found")
	CannotDeactivateSelf    = define("cannot_deactivate_self", http.StatusBadRequest, "Cannot deactivate your own account")
	CannotDemoteSelf        = define("cannot_demote_self", http.StatusBadRequest, "Cannot remove your own admin privileges")
	CannotDeleteSelf        = define("cannot_delete_self", http.StatusBadRequest, "Cannot delete your own account")
	CannotResetOwnTwoFactor = define("cannot_reset_own_two_factor", http.StatusBadRequest, "Cannot reset your own two-factor sign-in; turn it off in your profile")
	ScheduleTimeMalformed   = define("invalid_schedule_time", http.StatusBadRequest, "invalid schedule_time format: {{time}}")
	ScheduleTimeOutOfRange  = define("invalid_schedule_time", http.StatusBadRequest, "invalid schedule_time: {{time}}")
	ScheduleDayOutOfRange   = define("invalid_schedule_day", http.StatusBadRequest, "schedule_day must be 0–6")
	InvalidSyncFrequency    = define("invalid_sync_frequency", http.StatusBadRequest, "frequency must be 'manual', 'hourly', 'daily', or 'weekly'")
	InvalidSchedule         = define("invalid_schedule", http.StatusBadRequest, "schedule must be 'manual', 'daily', or 'weekly'")
	InvalidRetentionMode    = define("invalid_retention_mode", http.StatusBadRequest, "retention_mode must be 'days' or 'count'")
	RetentionValueTooSmall  = define("retention_value_too_small", http.StatusBadRequest, "retention_value must be >= 1")
	InvalidBackupID         = define("invalid_backup_id", http.StatusBadRequest, "invalid backup id")
	RestoreConfirmRequired  = define("restore_confirm_required", http.StatusBadRequest, "confirm must be true")
	RestoreFileRequired     = define("restore_file_required", http.StatusBadRequest, "file is required")
	RestoreFilenameRequired = define("restore_filename_required", http.StatusBadRequest, "filename is required")
	InvalidRestoreFilename  = define("invalid_restore_filename", http.StatusBadRequest, "invalid filename")
	SetupAlreadyComplete    = define("setup_already_complete", http.StatusForbidden, "setup already complete")
	SetupRestoreNotPending  = define("setup_restore_not_pending", http.StatusForbidden, "restore during setup is only available when no users exist")
	SetupRestoreCheckFailed = define("setup_restore_check_failed", http.StatusServiceUnavailable, "could not verify that setup is still pending; try again")
	BackupBusy              = define("backup_busy", http.StatusConflict, "A backup or restore operation is in progress; try again when it has finished")
	BackupAlreadyRunning    = define("backup_busy", http.StatusConflict, "A backup or restore operation is already in progress")
	BackupNotFound          = define("not_found", http.StatusNotFound, "backup not found")
	BackupFileNotFound      = define("not_found", http.StatusNotFound, "backup file not found")
	BackupTooLarge          = define("file_too_large", http.StatusBadRequest, "file too large (max {{size}})")
	BackupDamagedDetail     = define("backup_damaged_detail", http.StatusBadRequest, "{{error}}")
	BackupDamaged           = define("backup_damaged", http.StatusBadRequest, "the backup archive is damaged or incomplete")
	StoredBackupDamaged     = define("backup_damaged", http.StatusInternalServerError, "the backup archive is damaged or incomplete")
	BackupFromNewerVersion  = define("backup_from_newer_version", http.StatusBadRequest, "backup was created by a newer version of Nexorious (migration {{migration}}); this binary only supports up to migration {{max}} — upgrade before restoring")
	BackupTooOld            = define("backup_too_old", http.StatusBadRequest, "backup predates v0.17.1 (migration {{migration}}); restore requires a backup at migration {{min}} or later — upgrade the source instance to v0.17.1 first, or use export/import")
	BackupUnknownFormat     = define("backup_unknown_format", http.StatusBadRequest, "unknown manifest version {{version}} (max supported: {{max}})")
	RestoreForeignTables    = define("restore_foreign_tables", http.StatusConflict, "the database's public schema holds tables that are not Nexorious's ({{tables}}); move them to another schema or database first")
	RestoreBackgroundBusy   = define("restore_background_busy", http.StatusServiceUnavailable, "background work did not stop in time, so nothing was restored; the server is restarting, try again once it is back")
	URLRequired             = define("url_required", http.StatusBadRequest, "url is required")
	URLEmpty                = define("url_required", http.StatusBadRequest, "url cannot be empty")
	ChannelNameTaken        = define("name_taken", http.StatusConflict, "a channel with that name already exists")
	TestSendFailed          = define("test_send_failed", http.StatusBadGateway, "test send failed: {{error}}")
	// NotificationDestinationBlocked is a test send NOTIFY_BLOCKED_DESTINATIONS
	// refused. Its message is worded apart from notify.ErrDestinationBlocked,
	// which the message guard would otherwise flag as written outside this package.
	NotificationDestinationBlocked = define("notification_destination_blocked", http.StatusUnprocessableEntity, "notifications are not sent to that address from this server; an admin can allow it")
	// PushSubscriptionInvalid is a browser's push subscription that is not one
	// a browser hands out: an endpoint that is not an HTTPS URL, or malformed keys.
	PushSubscriptionInvalid = define("push_subscription_invalid", http.StatusBadRequest, "the browser's push subscription is not valid")
	// PushChannelGone is a test send to a push channel whose browser no longer
	// accepts pushes; the channel has been removed.
	PushChannelGone = define("push_channel_gone", http.StatusGone, "this browser no longer accepts push notifications, so it was removed; turn push on there again")
)

// Param is a named value an error's text is filled with.
type Param struct {
	Name  string
	Value any
}

// P names a param.
func P(name string, value any) Param { return Param{Name: name, Value: value} }

// Error is a coded API error. Echo answers with its status (StatusCode) and
// writes it with MarshalJSON.
type Error struct {
	code       Code
	params     map[string]any
	errorField bool
	cause      error
}

// New returns the error with code, its text filled from params.
func New(code Code, params ...Param) *Error {
	e := &Error{code: code}
	if len(params) > 0 {
		e.params = make(map[string]any, len(params))
		for _, p := range params {
			e.params[p.Name] = p.Value
		}
	}
	return e
}

// InErrorField makes the response put the English message under "error"
// rather than "message", for a route whose clients have always read it there.
func (e *Error) InErrorField() *Error {
	e.errorField = true
	return e
}

// Wrap makes e wrap cause, for a module whose callers test its errors
// against a sentinel: errors.Is(e, cause) holds, and Error reads
// "<message>: <cause>", the text fmt.Errorf("<message>: %w", cause) gave.
// The response still carries the message alone.
func (e *Error) Wrap(cause error) *Error {
	e.cause = cause
	return e
}

// Unwrap is the error Wrap was given, or nil.
func (e *Error) Unwrap() error { return e.cause }

// Code is the error's code.
func (e *Error) Code() Code { return e.code }

// StatusCode is the HTTP status the error answers with (echo.HTTPStatusCoder).
func (e *Error) StatusCode() int { return e.code.status }

// Error is the English message, followed by the wrapped error's (see Wrap).
func (e *Error) Error() string {
	if e.cause != nil {
		return e.Message() + ": " + e.cause.Error()
	}
	return e.Message()
}

var placeholder = regexp.MustCompile(`{{\s*([^}\s]+)\s*}}`)

// Message is the English message with its placeholders filled. A
// placeholder with no param is left as it is.
func (e *Error) Message() string {
	if len(e.params) == 0 || !strings.Contains(e.code.message, "{{") {
		return e.code.message
	}
	return placeholder.ReplaceAllStringFunc(e.code.message, func(m string) string {
		v, ok := e.params[placeholder.FindStringSubmatch(m)[1]]
		if !ok {
			return m
		}
		return fmt.Sprint(v)
	})
}

// MarshalJSON writes the response body: the English message under "message"
// (or "error", see InErrorField), the code, and the params when there are any.
func (e *Error) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.Body())
}

// Body is the response body as a map, for a handler that answers with more
// fields than the error's own: it adds them and writes the map itself.
func (e *Error) Body() map[string]any {
	key := "message"
	if e.errorField {
		key = "error"
	}
	body := map[string]any{key: e.Message(), "code": e.code.id}
	if len(e.params) > 0 {
		body["params"] = e.params
	}
	return body
}
