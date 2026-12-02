package notify

import (
	"encoding/json"
	"strings"
)

// Format renders a (title, body) pair for an event type + payload in the
// language named by lang (resolved with ResolveLanguage), plus any
// payload-decode error. Unknown types and malformed payloads fall back to a
// generic, never-empty message in that language; on a decode failure the body
// omits the untrusted fields rather than rendering zero-valued data. Callers
// should log a non-nil decodeErr (it signals schema drift or a corrupt stored
// payload).
func Format(lang, eventType string, payload json.RawMessage) (title, body string, decodeErr error) {
	lang = ResolveLanguage(lang)
	t := func(id string, data map[string]any) string { return tr(lang, id, data, nil) }
	sf := func(storefront string) map[string]any {
		return map[string]any{"Storefront": fallback(storefront, t("word_library", nil))}
	}

	switch eventType {
	case TypeSyncFailed:
		var p SyncFailedPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_failed_title", nil)
		if decodeErr != nil {
			body = t("sync_failed_body_fallback", nil)
		} else {
			data := sf(p.Storefront)
			data["Error"] = fallback(p.Error, t("unknown_error", nil))
			body = t("sync_failed_body", data)
		}

	case TypeSyncRecovered:
		var p SyncRecoveredPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_recovered_title", nil)
		if decodeErr != nil {
			body = t("sync_recovered_body_fallback", nil)
		} else {
			body = t("sync_recovered_body", sf(p.Storefront))
		}

	case TypeSyncAuthExpired:
		var p SyncAuthExpiredPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_auth_expired_title", nil)
		if decodeErr != nil || strings.TrimSpace(p.Storefront) == "" {
			body = t("sync_auth_expired_body_fallback", nil)
		} else {
			body = t("sync_auth_expired_body", map[string]any{"Storefront": p.Storefront})
		}

	case TypeSyncCompleted:
		var p SyncCompletedPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_completed_title", nil)
		if decodeErr != nil {
			body = t("sync_completed_body_fallback", nil)
		} else {
			body = t("sync_completed_body", sf(p.Storefront))
		}

	case TypeSyncCompletedWithErrors:
		var p SyncCompletedWithErrorsPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_completed_with_errors_title", nil)
		if decodeErr != nil {
			body = t("sync_completed_with_errors_body_fallback", sf(p.Storefront))
		} else {
			data := sf(p.Storefront)
			data["Count"] = p.Failed
			body = tr(lang, "sync_completed_with_errors_body", data, p.Failed)
		}

	case TypeSyncNeedsReview:
		var p SyncNeedsReviewPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_needs_review_title", nil)
		if decodeErr != nil {
			body = t("sync_needs_review_body_fallback", sf(p.Storefront))
		} else {
			data := sf(p.Storefront)
			data["Count"] = p.Count
			body = tr(lang, "sync_needs_review_body", data, p.Count)
		}

	case TypeSyncDiff:
		var p SyncDiffPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("sync_diff_title", nil)
		if decodeErr != nil {
			body = t("sync_diff_body_fallback", nil)
		} else {
			if p.Storefront != "" {
				title = t("sync_diff_title_storefront", map[string]any{"Storefront": p.Storefront})
			}
			body = formatDiff(lang, p.Added, p.Removed)
		}

	case TypeImportCompleted:
		title, body = t("import_completed_title", nil), t("import_completed_body", nil)
	case TypeImportFailed:
		var p ImportFailedPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("import_failed_title", nil)
		body = failBody(p.Error, t("import_failed_body", nil), decodeErr)
	case TypeExportCompleted:
		title, body = t("export_completed_title", nil), t("export_completed_body", nil)
	case TypeExportFailed:
		var p ExportFailedPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("export_failed_title", nil)
		body = failBody(p.Error, t("export_failed_body", nil), decodeErr)

	case TypeAdminBackupCompleted:
		title, body = t("backup_completed_title", nil), t("backup_completed_body", nil)
	case TypeAdminBackupFailed:
		var p BackupFailedPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("backup_failed_title", nil)
		body = failBody(p.Error, t("backup_failed_body", nil), decodeErr)
	case TypeAdminMaintCompleted:
		var p MaintPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("maint_completed_title", nil)
		body = maintBody(p.Action, p.Error, t("maint_completed_body", nil), decodeErr)
	case TypeAdminMaintFailed:
		var p MaintPayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("maint_failed_title", nil)
		body = maintBody(p.Action, p.Error, t("maint_failed_body", nil), decodeErr)

	case TypeAdminVersionAvailable:
		var p VersionAvailablePayload
		decodeErr = json.Unmarshal(payload, &p)
		title = t("version_available_title", nil)
		if decodeErr != nil {
			body = t("version_available_body_fallback", nil)
		} else {
			body = t("version_available_body", map[string]any{
				"Available": fallback(p.AvailableVersion, t("version_newer", nil)),
				"Current":   fallback(p.CurrentVersion, t("version_unknown", nil)),
				"URL":       fallback(p.ReleaseURL, "https://github.com/drzero42/nexorious/releases"),
			})
		}
	}

	if title == "" {
		title = eventType
		if meta, ok := Meta(eventType); ok {
			title = meta.Label
		}
	}
	if body == "" {
		body = t("generic_body", map[string]any{"Type": eventType})
	}
	if body == "" {
		// Never-empty safety net: reached only if even the English catalog
		// cannot render generic_body, which the catalog tests rule out.
		body = "An event occurred: " + eventType
	}
	return title, body, decodeErr
}

func formatDiff(lang string, added, removed []DiffGame) string {
	var b strings.Builder
	section := func(id, sign string, games []DiffGame) {
		if len(games) == 0 {
			return
		}
		b.WriteString(tr(lang, id, map[string]any{"Count": len(games)}, nil))
		b.WriteString("\n")
		for _, g := range games {
			b.WriteString("  " + sign + " " + g.Title)
			if len(g.Platforms) > 0 {
				b.WriteString(" [" + strings.Join(g.Platforms, ", ") + "]")
			}
			b.WriteString("\n")
		}
	}
	section("sync_diff_added", "+", added)
	section("sync_diff_removed", "-", removed)
	if b.Len() == 0 {
		return tr(lang, "sync_diff_no_changes", nil, nil)
	}
	return strings.TrimRight(b.String(), "\n")
}

// failBody renders "<prefix>: <error>", or "<prefix>." when the error is empty
// or the payload failed to decode.
func failBody(errMsg, prefix string, decodeErr error) string {
	if decodeErr != nil || errMsg == "" {
		return prefix + "."
	}
	return prefix + ": " + errMsg
}

// maintBody renders "<prefix> (action) - error.", omitting any part that is
// absent or that could not be decoded.
func maintBody(action, errMsg, prefix string, decodeErr error) string {
	parts := []string{prefix}
	if decodeErr == nil {
		if action != "" {
			parts = append(parts, "("+action+")")
		}
		if errMsg != "" {
			parts = append(parts, "- "+errMsg)
		}
	}
	return strings.Join(parts, " ") + "."
}

func fallback(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
