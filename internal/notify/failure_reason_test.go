package notify

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/jobfailure"
)

// A failure code with no text in the Go catalogs would render every
// notification that carries it with its English reason.
func TestCatalogs_EveryFailureCodeHasText(t *testing.T) {
	en := loadRawCatalog(t, DefaultLanguage)
	for _, id := range jobfailure.Codes() {
		if _, ok := en[failureMessageID(id)]; !ok {
			t.Errorf("failure code %q has no %q in internal/notify/locales/en.json", id, failureMessageID(id))
		}
	}
}

// formatStored renders a payload as Format sees it after the event was stored:
// marshalled to JSON and read back, so a number param is a float64.
func formatStored(t *testing.T, lang, eventType string, payload any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	_, body, err := Format(lang, eventType, raw)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestFormat_CodedFailureReason(t *testing.T) {
	creds := jobfailure.StorefrontCredentialsRejected
	cases := []struct {
		name      string
		lang      string
		eventType string
		payload   any
		want      string
	}{
		{
			"sync, Spanish", "es", TypeSyncFailed,
			SyncFailedPayload{Storefront: "Steam", Error: creds.Message, Code: creds.Code.ID()},
			"La sincronización de Steam falló: la tienda no aceptó el inicio de sesión guardado. Vuelve a conectar la tienda.",
		},
		{
			"sync, English", "en", TypeSyncFailed,
			SyncFailedPayload{Storefront: "Steam", Error: creds.Message, Code: creds.Code.ID()},
			"Your Steam sync failed: the storefront did not accept the saved sign-in. Connect the storefront again.",
		},
		{
			"import, Spanish", "es", TypeImportFailed,
			ImportFailedPayload{Error: jobfailure.ImportUploadLost.Message, Code: jobfailure.ImportUploadLost.Code.ID()},
			"Tu importación falló: se interrumpió mientras se leía el archivo subido. Vuelve a iniciar la importación.",
		},
		{
			"export, Spanish", "es", TypeExportFailed,
			ExportFailedPayload{Error: jobfailure.DispatchLost.Message, Code: jobfailure.DispatchLost.Code.ID()},
			"Tu exportación falló: se interrumpió. Vuelve a iniciarla.",
		},
		{
			"unknown code renders the English error", "es", TypeSyncFailed,
			SyncFailedPayload{Storefront: "Steam", Error: "old reason", Code: "renamed_since"},
			"La sincronización de Steam falló: old reason",
		},
		{
			"missing param renders the English error", "es", TypeSyncFailed,
			SyncFailedPayload{Storefront: "Steam", Error: "empty library", Code: jobfailure.EmptyLibrary(3).Code.ID(), Params: map[string]any{"known": 3}},
			"La sincronización de Steam falló: empty library",
		},
		{
			"stored before the change: no code", "es", TypeExportFailed,
			ExportFailedPayload{Error: "disk full"},
			"Tu exportación falló: disk full",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatStored(t, tc.lang, tc.eventType, tc.payload); got != tc.want {
				t.Errorf("body = %q, want %q", got, tc.want)
			}
		})
	}
}

// The count comes back from a stored payload as a float64: it must still pick
// the plural form and print as an integer.
func TestFormat_EmptyLibraryCountFromStoredPayload(t *testing.T) {
	cases := []struct {
		lang  string
		count int64
		want  string
	}{
		{"es", 1, "mientras se conoce 1 juego,"},
		{"es", 2, "mientras se conocen 2 juegos,"},
		{"es", 1000000, "mientras se conocen 1000000 de juegos,"},
		{"en", 1, "while 1 game is known,"},
		{"en", 2000000, "while 2000000 games are known,"},
	}
	for _, tc := range cases {
		r := jobfailure.EmptyLibrary(tc.count)
		body := formatStored(t, tc.lang, TypeSyncFailed, SyncFailedPayload{Storefront: "Steam", Error: r.Message, Code: r.Code.ID(), Params: r.Params})
		if !strings.Contains(body, tc.want) {
			t.Errorf("%s count=%d: body = %q, want it to contain %q", tc.lang, tc.count, body, tc.want)
		}
	}
}

// The failed-item count of a completed import is rendered from Failed, also
// for an event stored before the change, whose Error is the English text.
func TestFormat_ImportFailedItems(t *testing.T) {
	cases := []struct {
		lang   string
		failed int
		want   string
	}{
		{"es", 1, "Tu importación falló: 1 elemento no se pudo importar"},
		{"es", 3, "Tu importación falló: 3 elementos no se pudieron importar"},
		{"en", 1, "Your import failed: 1 item failed to import"},
		{"en", 3, "Your import failed: 3 items failed to import"},
	}
	for _, tc := range cases {
		p := ImportFailedPayload{JobID: "j", Failed: tc.failed, Error: "N item(s) failed to import"}
		if got := formatStored(t, tc.lang, TypeImportFailed, p); got != tc.want {
			t.Errorf("%s failed=%d: body = %q, want %q", tc.lang, tc.failed, got, tc.want)
		}
	}
}

func TestFormat_IGDBNotConfiguredMaintenanceHasOnePeriod(t *testing.T) {
	r := jobfailure.IGDBNotConfiguredDispatch
	p := MaintPayload{Action: "metadata_refresh_dispatch", Error: r.Message, Code: r.Code.ID()}
	want := map[string]string{
		"en": "Maintenance task failed (metadata_refresh_dispatch) - IGDB is not set up on this server. Add the IGDB credentials to the server's configuration.",
		"es": "La tarea de mantenimiento falló (metadata_refresh_dispatch) - IGDB no está configurado en este servidor. Añade las credenciales de IGDB a la configuración del servidor.",
	}
	for lang, w := range want {
		if got := formatStored(t, lang, TypeAdminMaintFailed, p); got != w {
			t.Errorf("%s: body = %q, want %q", lang, got, w)
		}
	}
	// A raw maintenance error keeps the period the sentence adds.
	raw := MaintPayload{Action: "prune_events", Error: "connection refused"}
	if got := formatStored(t, "en", TypeAdminMaintFailed, raw); got != "Maintenance task failed (prune_events) - connection refused." {
		t.Errorf("raw error: body = %q", got)
	}
}
