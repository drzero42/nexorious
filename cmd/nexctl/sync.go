package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
	"github.com/drzero42/nexorious/internal/cliui"
	"github.com/drzero42/nexorious/internal/enum"
)

// storefrontCredField describes one credential field for a storefront.
type storefrontCredField struct {
	bodyKey  string // JSON key sent in the request body
	flagName string // cobra flag name (without --)
	label    string // prompt label shown to the user
	secret   bool   // whether to hide input (ReadPassword vs Prompt)
}

// storefrontCreds maps each storefront slug to its required credential fields.
var storefrontCreds = map[string][]storefrontCredField{
	"steam": {
		{bodyKey: "steam_id", flagName: "steam-id", label: "Steam profile address, custom URL name or SteamID64", secret: false},
		{bodyKey: "web_api_key", flagName: "api-key", label: "Steam Web API key", secret: true},
	},
	"playstation-store": {
		{bodyKey: "npsso_token", flagName: "npsso", label: "PSN npsso token", secret: true},
	},
	"epic-games-store": {
		{bodyKey: "auth_code", flagName: "auth-code", label: "Epic auth code", secret: true},
	},
	"gog": {
		{bodyKey: "auth_code", flagName: "auth-code", label: "GOG auth code", secret: true},
	},
	"humble-bundle": {
		{bodyKey: "session_cookie", flagName: "session-cookie", label: "Humble session cookie", secret: true},
	},
	// amazon-games, itch-io and nintendo-eshop are two steps: without --attempt-id, connect
	// first starts a sign-in (startSignIn) and fills it in.
	"amazon-games": {
		{bodyKey: "attempt_id", flagName: "attempt-id", label: "Sign-in attempt id", secret: false},
		{bodyKey: "redirect_url", flagName: "redirect-url", label: "Address Amazon took you to", secret: false},
	},
	"itch-io": {
		{bodyKey: "attempt_id", flagName: "attempt-id", label: "Sign-in attempt id", secret: false},
		{bodyKey: "auth_code", flagName: "auth-code", label: "Code itch.io showed you", secret: true},
	},
	"nintendo-eshop": {
		{bodyKey: "attempt_id", flagName: "attempt-id", label: "Sign-in attempt id", secret: false},
		{bodyKey: "link", flagName: "link", label: "Link of the \"Select this person\" button", secret: true},
	},
}

// twoStepSignIn is how connect starts a two-step sign-in: the flag the
// second step reads, what to tell the user to do at the address, and how
// long the attempt lasts.
type twoStepSignIn struct {
	name      string // the store, for messages
	finish    string // the flag holding what the user brings back
	what      string // placeholder for it in the printed command
	afterOpen string // what to do at the address
}

var twoStepSignIns = map[string]twoStepSignIn{
	"amazon-games":   {name: "Amazon", finish: "redirect-url", what: "<address>", afterOpen: "sign in to Amazon, then copy the address of the page you land on"},
	"itch-io":        {name: "itch.io", finish: "auth-code", what: "<code>", afterOpen: "approve Nexorious on itch.io, then copy the code it shows"},
	"nintendo-eshop": {name: "Nintendo", finish: "link", what: "<link>", afterOpen: "sign in to Nintendo, then right-click the \"Select this person\" button and copy its link"},
}

func newSyncCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "sync", Short: "Manage storefront sync"}
	cmd.AddCommand(newSyncStatusCmd(), newSyncConnectCmd(), newSyncDisconnectCmd(),
		newSyncConfigCmd(), newSyncRunCmd(), newSyncResetCmd(),
		newSyncReviewCmd(), newSyncResolveCmd(), newSyncSkipCmd(), newSyncRetryCmd())
	return cmd
}

func newSyncConnectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connect <storefront>",
		Short: "Configure credentials for a storefront",
		Long: `Configure credentials for a storefront.

Flag reference by storefront:
  steam              --steam-id, --api-key
  playstation-store  --npsso
  epic-games-store   --auth-code
  gog                --auth-code
  humble-bundle      --session-cookie
  amazon-games       --redirect-url (and --attempt-id from an earlier run);
                     without --attempt-id it prints the Amazon sign-in address first
  itch-io            --auth-code (and --attempt-id from an earlier run);
                     without --attempt-id it prints the itch.io address first
  nintendo-eshop     --link (and --attempt-id from an earlier run);
                     without --attempt-id it prints the Nintendo address first
  microsoft-store    no flags: it prints a code to enter at microsoft.com/link
                     and waits for you to enter it; off a terminal it prints
                     the command that finishes the sign-in instead
                     (--attempt-id)`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}

			if sf == microsoftStore {
				return connectMicrosoftStore(cmd, c, p.Key)
			}

			fields, ok := storefrontCreds[sf]
			if !ok {
				return fmt.Errorf("no credential fields defined for storefront %q", sf)
			}

			if two, ok := twoStepSignIns[sf]; ok {
				done, err := startSignIn(cmd, c, p.Key, sf, two)
				if err != nil || done {
					return err
				}
			}

			src := cmd.InOrStdin()
			in := bufio.NewReader(src)
			body := make(map[string]string, len(fields))
			for _, f := range fields {
				val, _ := cmd.Flags().GetString(f.flagName) //nolint:errcheck // absent flag yields ""
				if val == "" && interactive(cmd) {
					if f.secret {
						val, err = cliui.ReadPassword(in, src, out, f.label+": ")
					} else {
						val, err = cliui.Prompt(in, out, f.label+": ")
					}
					if err != nil {
						return err
					}
				}
				if val == "" {
					return fmt.Errorf("missing --%s for %s", f.flagName, sf)
				}
				body[f.bodyKey] = val
			}

			conn, err := c.ConnectStorefront(cmd.Context(), p.Key, sf, body)
			if err != nil {
				return fmt.Errorf("connect failed: %w", err)
			}
			return reportConnected(out, sf, conn)
		},
	}
	f := cmd.Flags()
	f.String("steam-id", "", "Steam profile address, custom URL name or SteamID64 (steam only)")
	f.String("api-key", "", "Steam Web API key (steam only)")
	f.String("npsso", "", "PSN npsso token (playstation-store only)")
	f.String("auth-code", "", "Auth code (epic-games-store, gog, itch-io)")
	f.String("session-cookie", "", "Session cookie (humble-bundle only)")
	f.String("attempt-id", "", "Sign-in attempt id from an earlier run (amazon-games, itch-io, microsoft-store, nintendo-eshop)")
	f.String("redirect-url", "", "Address Amazon took you to after signing in (amazon-games only)")
	f.String("link", "", "Link of Nintendo's \"Select this person\" button (nintendo-eshop only)")
	return cmd
}

// reportConnected prints the outcome of a connect. An older server answers a
// refused Steam sign-in with 200 and no connected field, so only connected:
// true means connected.
func reportConnected(out io.Writer, sf string, conn cliclient.Connection) error {
	if !conn.Connected {
		return errors.New("connect failed: the server did not report the storefront as connected")
	}
	if conn.Account != "" {
		fmt.Fprintf(out, "connected %s as %s\n", sf, conn.Account)
		return nil
	}
	fmt.Fprintf(out, "connected %s\n", sf)
	return nil
}

const microsoftStore = "microsoft-store"

// microsoftStorePoll turns the server's polling interval, in seconds, into
// the wait between two tries.
func microsoftStorePoll(seconds int) time.Duration {
	if seconds <= 0 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}

// connectMicrosoftStore signs in to the Microsoft Store: the user enters a
// code on Microsoft's site, with nothing to bring back. On a terminal it
// waits for them; off one it prints the command that finishes the sign-in,
// which --attempt-id runs.
func connectMicrosoftStore(cmd *cobra.Command, c *cliclient.Client, key string) error {
	out := cmd.OutOrStdout()
	attempt, _ := cmd.Flags().GetString("attempt-id") //nolint:errcheck // absent flag yields ""
	if attempt != "" {
		conn, pending, err := c.ConnectMicrosoftStore(cmd.Context(), key, attempt)
		if err != nil {
			return fmt.Errorf("connect failed: %w", err)
		}
		if pending {
			return errors.New("connect failed: the code has not been entered yet; enter it, then run this again")
		}
		return reportConnected(out, microsoftStore, conn)
	}
	login, err := c.StartMicrosoftStoreSignIn(cmd.Context(), key)
	if err != nil {
		return fmt.Errorf("start Microsoft sign-in failed: %w", err)
	}
	minutes := login.ExpiresIn / 60
	fmt.Fprintf(out, "Open %s and enter this code within %d minutes:\n\n  %s\n\n", login.VerificationURI, minutes, login.UserCode)
	if !interactive(cmd) {
		fmt.Fprintf(out, "Then run:\n  nexctl%s sync connect %s --attempt-id %s\n", profileFlag(cmd), microsoftStore, login.AttemptID)
		return nil
	}
	fmt.Fprintln(out, "Waiting for you to enter the code...")
	conn, err := clientops.WaitForMicrosoftStore(cmd.Context(), c, key, login.AttemptID, microsoftStorePoll(login.Interval))
	if err != nil {
		return fmt.Errorf("connect failed: %w", err)
	}
	return reportConnected(out, microsoftStore, conn)
}

// profileFlag is the --profile flag to repeat in a printed command. A
// sign-in attempt is encrypted with the key of the server this profile
// points at, so the command that finishes it must name the same profile.
func profileFlag(cmd *cobra.Command) string {
	name, _ := cmd.Flags().GetString("profile") //nolint:errcheck // absent flag yields ""
	if name == "" {
		return ""
	}
	return " --profile '" + strings.ReplaceAll(name, "'", `'\''`) + "'"
}

// startSignIn starts a two-step sign-in unless --attempt-id names one,
// prints the address to open, and sets --attempt-id for the field loop, which
// then prompts for what the user brings back. Off a TTY there is nothing to
// read it from, so it prints the command that finishes the sign-in and
// reports done.
func startSignIn(cmd *cobra.Command, c *cliclient.Client, key, sf string, two twoStepSignIn) (done bool, err error) {
	out := cmd.OutOrStdout()
	attempt, _ := cmd.Flags().GetString("attempt-id") //nolint:errcheck // absent flag yields ""
	if attempt != "" {
		return false, nil
	}
	if v, _ := cmd.Flags().GetString(two.finish); v != "" { //nolint:errcheck // absent flag yields ""
		// What the user brings back only finishes the attempt it was made for.
		return false, fmt.Errorf("--%s needs the --attempt-id printed with its sign-in address; run without --%s to start one", two.finish, two.finish)
	}
	login, err := c.StartSignIn(cmd.Context(), key, sf)
	if err != nil {
		return false, fmt.Errorf("start %s sign-in failed: %w", two.name, err)
	}
	fmt.Fprintf(out, "Open this address, %s:\n\n  %s\n\n", two.afterOpen, login.LoginURL)
	if !interactive(cmd) {
		fmt.Fprintf(out, "Then, within 15 minutes, run:\n  nexctl%s sync connect %s --attempt-id %s --%s '%s'\n", profileFlag(cmd), sf, login.AttemptID, two.finish, two.what)
		return true, nil
	}
	return false, cmd.Flags().Set("attempt-id", login.AttemptID)
}

func newSyncDisconnectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "disconnect <storefront>",
		Short: "Remove stored credentials for a storefront",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}

			in := bufio.NewReader(cmd.InOrStdin())
			ok, err := cliui.Confirm(in, out, fmt.Sprintf("Disconnect %s?", sf), flagBool(cmd, "yes"))
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(out, "Aborted.")
				return nil
			}

			if err := c.DisconnectStorefront(cmd.Context(), p.Key, sf); err != nil {
				return fmt.Errorf("disconnect failed: %w", err)
			}
			fmt.Fprintf(out, "disconnected %s\n", sf)
			return nil
		},
	}
	return cmd
}

func newSyncStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [storefront]",
		Short: "Show sync status (all storefronts, or one)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}

			if len(args) == 0 {
				configs, err := c.ListSyncConfigs(cmd.Context(), p.Key)
				if err != nil {
					return fmt.Errorf("list sync configs failed: %w", err)
				}
				if flagBool(cmd, "json") {
					return cliui.EncodeJSON(out, configs)
				}
				if flagBool(cmd, "quiet") {
					for _, cfg := range configs {
						fmt.Fprintln(out, cfg.Storefront)
					}
					return nil
				}
				if len(configs) == 0 {
					fmt.Fprintln(out, "No sync configs.")
					return nil
				}
				tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
				fmt.Fprintln(tw, "STOREFRONT\tCONNECTED\tFREQUENCY\tLAST-SYNCED\tCREDENTIALS-ERROR\tDISABLED")
				for _, cfg := range configs {
					lastSynced := "never"
					if cfg.LastSyncedAt != nil {
						lastSynced = *cfg.LastSyncedAt
					}
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", cfg.Storefront, yesNo(cfg.Connected), cfg.Frequency, lastSynced, yesNo(cfg.CredentialsError), yesNo(cfg.Disabled))
				}
				return tw.Flush()
			}

			// One arg: resolve storefront then show its status.
			storefront, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}
			status, err := c.GetSyncStatus(cmd.Context(), p.Key, storefront)
			if err != nil {
				return fmt.Errorf("get sync status failed: %w", err)
			}
			if flagBool(cmd, "json") {
				return cliui.EncodeJSON(out, status)
			}
			lastSynced := "never"
			if status.LastSyncedAt != nil {
				lastSynced = *status.LastSyncedAt
			}
			activeJobID := "-"
			if status.ActiveJobID != nil {
				activeJobID = *status.ActiveJobID
			}
			syncing := "no"
			if status.IsSyncing {
				syncing = "yes"
			}
			fmt.Fprintf(out, "storefront:      %s\n", status.Storefront)
			fmt.Fprintf(out, "syncing:         %s\n", syncing)
			fmt.Fprintf(out, "active job id:   %s\n", activeJobID)
			fmt.Fprintf(out, "last synced:     %s\n", lastSynced)
			fmt.Fprintf(out, "external games:  %d\n", status.ExternalGameCount)
			return nil
		},
	}
}

func newSyncConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config <storefront>",
		Short: "Show or update sync configuration for a storefront",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}

			if cmd.Flags().Changed("frequency") {
				freq, err := cmd.Flags().GetString("frequency")
				if err != nil {
					return err
				}
				cfg, err := c.UpdateSyncConfig(cmd.Context(), p.Key, sf, freq)
				if err != nil {
					return fmt.Errorf("update sync config failed: %w", err)
				}
				if flagBool(cmd, "json") {
					return cliui.EncodeJSON(out, cfg)
				}
				fmt.Fprintf(out, "%s sync frequency: %s\n", cfg.Storefront, cfg.Frequency)
				return nil
			}

			cfg, err := c.GetSyncConfig(cmd.Context(), p.Key, sf)
			if err != nil {
				return fmt.Errorf("get sync config failed: %w", err)
			}
			if flagBool(cmd, "json") {
				return cliui.EncodeJSON(out, cfg)
			}
			lastSynced := "never"
			if cfg.LastSyncedAt != nil {
				lastSynced = *cfg.LastSyncedAt
			}
			fmt.Fprintf(out, "storefront:         %s\n", cfg.Storefront)
			fmt.Fprintf(out, "frequency:          %s\n", cfg.Frequency)
			fmt.Fprintf(out, "connected:          %s\n", yesNo(cfg.Connected))
			fmt.Fprintf(out, "last synced:        %s\n", lastSynced)
			fmt.Fprintf(out, "credentials error:  %s\n", yesNo(cfg.CredentialsError))
			fmt.Fprintf(out, "disabled:           %s\n", yesNo(cfg.Disabled))
			return nil
		},
	}
	cmd.Flags().String("frequency", "", "Sync frequency: "+strings.Join(enum.AllSyncFrequencies(), ", "))
	return cmd
}

func newSyncRunCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run <storefront>",
		Short: "Trigger a sync for a storefront",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}
			result, err := c.TriggerSync(cmd.Context(), p.Key, sf)
			if err != nil {
				return fmt.Errorf("trigger sync failed: %w", err)
			}
			if flagBool(cmd, "json") {
				return cliui.EncodeJSON(out, result)
			}
			fmt.Fprintf(out, "started %s sync (job %s)\n", result.Storefront, result.JobID)
			return nil
		},
	}
}

func newSyncResetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reset <storefront>",
		Short: "Delete all synced data for a storefront",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}

			in := bufio.NewReader(cmd.InOrStdin())
			ok, err := cliui.Confirm(in, out, fmt.Sprintf("Delete ALL synced data for %s? This cannot be undone.", sf), flagBool(cmd, "yes"))
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(out, "Aborted.")
				return nil
			}

			if err := c.ResetSyncData(cmd.Context(), p.Key, sf); err != nil {
				return fmt.Errorf("reset sync data failed: %w", err)
			}
			fmt.Fprintf(out, "reset %s sync data\n", sf)
			return nil
		},
	}
}

// resolveExternalRef resolves an external-game ref from the given storefront's
// list to the id a decision is sent to (clientops.ResolveExternalDecision).
// UUID matching is exact, against entries and their editions; title matching is
// case-insensitive. When the ref is ambiguous, on a non-interactive session it
// returns an error listing the choices; on an interactive session it presents
// a numbered picker. With onlyThisEdition the choices are editions, else
// entries; each line tells them apart by id, storefront id and platforms.
func resolveExternalRef(cmd *cobra.Command, c *cliclient.Client, key, sf, ref string, onlyThisEdition bool) (clientops.ExternalTarget, error) {
	target, found, err := clientops.ResolveExternalDecision(cmd.Context(), c, key, sf, ref, onlyThisEdition)
	if err != nil || found == nil {
		return target, err
	}
	noun := "external games"
	if onlyThisEdition {
		noun = "editions"
	}
	line := func(m *externalMatch) string { return m.line }
	m, err := chooseMatch(cmd, ref, externalMatches(found), matchText[externalMatch]{
		none:   "no external game matching %q",
		noun:   noun,
		rerun:  "an id",
		listed: line,
		picked: line,
		prompt: "Select",
	})
	if err != nil {
		return clientops.ExternalTarget{}, err
	}
	return m.target, nil
}

// externalMatch is one line of a choice between entries or editions.
type externalMatch struct {
	target clientops.ExternalTarget
	line   string
}

// externalMatches formats the matches of an ambiguous ref: a line has the id,
// the storefront's id, the platforms and the title (with the IGDB title).
func externalMatches(found []clientops.ExternalCandidate) []externalMatch {
	out := make([]externalMatch, len(found))
	for i, cand := range found {
		title := cand.Game.Title
		if cand.Game.IgdbTitle != nil {
			title += " -> " + *cand.Game.IgdbTitle
		}
		out[i] = externalMatch{
			target: clientops.ExternalTarget{ID: cand.ID, Title: cand.Game.Title},
			line:   externalMatchLine(cand.ID, cand.ExternalID, cand.Platforms, title),
		}
	}
	return out
}

func externalMatchLine(id, externalID string, platforms []string, title string) string {
	plats := strings.Join(platforms, ",")
	if plats == "" {
		plats = "-"
	}
	return fmt.Sprintf("%s  %s  %s  %s", id, externalID, plats, title)
}

func newSyncResolveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resolve <storefront> <ref>",
		Short: "Manually match an external game to an IGDB id",
		Long: `Manually match an external game to an IGDB id.

Works on any game in the storefront's list: an Unmatched one, or a matched
one whose match is wrong. The game and its other editions are written to the library
at once. The server refuses while a sync is still working on the game;
run it again once the sync is done.

With --only-this-edition only the edition the ref names is matched; the
other editions keep their match and their library game. Give an edition's
id, or a title with one edition; for any other title nexctl lists the
editions to choose from (id, storefront id, platforms). This takes two
same-title games apart; rematching the edition back onto the others' match
puts them together again.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}
			igdbID, err := cmd.Flags().GetInt("igdb-id")
			if err != nil {
				return err
			}
			if igdbID == 0 {
				return fmt.Errorf("--igdb-id is required")
			}
			orphanAction, err := cmd.Flags().GetString("orphan-action")
			if err != nil {
				return err
			}
			only := flagBool(cmd, "only-this-edition")
			eg, err := resolveExternalRef(cmd, c, p.Key, sf, args[1], only)
			if err != nil {
				return err
			}
			if err := c.MatchExternalGame(cmd.Context(), p.Key, eg.ID, igdbID, orphanAction, only); err != nil {
				return fmt.Errorf("resolve failed: %w", err)
			}
			fmt.Fprintf(out, "resolved %s -> igdb %d\n", eg.Title, igdbID)
			return nil
		},
	}
	cmd.Flags().Int("igdb-id", 0, "IGDB game id to match to (required)")
	cmd.Flags().String("orphan-action", "", "keep or remove: what to do with a library game the rematch would leave with no storefront link")
	cmd.Flags().Bool("only-this-edition", false, "match only the edition the ref names, not its other editions")
	return cmd
}

func newSyncSkipCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skip <storefront> <ref>",
		Short: "Skip an external game and its editions",
		Long: `Skip an external game and its other editions: the sync leaves them
unmatched, and any open review item of theirs ends. A skip does not remove
the game from the library.

With --only-this-edition only the edition the ref names is skipped, for
example one platform of a package the storefront sells for several. Give an
edition's id, or a title with one edition; for any other title nexctl lists
the editions to choose from (id, storefront id, platforms).`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}
			only := flagBool(cmd, "only-this-edition")
			eg, err := resolveExternalRef(cmd, c, p.Key, sf, args[1], only)
			if err != nil {
				return err
			}
			in := bufio.NewReader(cmd.InOrStdin())
			prompt := fmt.Sprintf("Skip %s?", eg.Title)
			if only {
				prompt = fmt.Sprintf("Skip the edition %s of %s?", eg.ID, eg.Title)
			}
			ok, err := cliui.Confirm(in, out, prompt, flagBool(cmd, "yes"))
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(out, "Aborted.")
				return nil
			}
			if err := c.SkipExternalGame(cmd.Context(), p.Key, eg.ID, only); err != nil {
				return fmt.Errorf("skip failed: %w", err)
			}
			fmt.Fprintf(out, "skipped %s\n", eg.Title)
			return nil
		},
	}
	cmd.Flags().Bool("only-this-edition", false, "skip only the edition the ref names, not its other editions")
	return cmd
}

func newSyncRetryCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "retry <storefront>",
		Short: "Re-queue failed external games for a storefront",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}
			if err := c.RetryFailedExternalGames(cmd.Context(), p.Key, sf); err != nil {
				return fmt.Errorf("retry failed: %w", err)
			}
			fmt.Fprintf(out, "re-queued failed %s games\n", sf)
			return nil
		},
	}
}

func newSyncReviewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "review <storefront>",
		Short: "Interactively match or skip a storefront's Unmatched games",
		Long: `Walk through a storefront's Unmatched games: find each one's IGDB match
or skip it. A game is Unmatched when no sync could match it, when you
unskipped it before it was ever matched, or when a sync stopped before it
reached it. The next sync tries to match them again.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !interactive(cmd) {
				return fmt.Errorf("review is interactive; use 'sync resolve'/'sync skip' off a terminal")
			}
			out := cmd.OutOrStdout()
			p, c, err := connect(cmd)
			if err != nil {
				return err
			}
			sf, err := clientops.ResolveStorefront(cmd.Context(), c, p.Key, args[0])
			if err != nil {
				return err
			}
			all, err := c.ListExternalGames(cmd.Context(), p.Key, sf)
			if err != nil {
				return fmt.Errorf("list external games failed: %w", err)
			}
			var pending []reviewItem
			for _, eg := range clientops.Unmatched(all) {
				it := reviewItem{id: eg.ID, title: eg.Title}
				if eg.StoreURL != nil {
					it.detail = *eg.StoreURL
				}
				pending = append(pending, it)
			}
			if len(pending) == 0 {
				fmt.Fprintln(out, "Nothing to review.")
				return nil
			}
			ctx := cmd.Context()
			review{
				search: searchIGDB(ctx, c, p.Key),
				match: func(it *reviewItem, igdbID int) error {
					return c.MatchExternalGame(ctx, p.Key, it.id, igdbID, "", false)
				},
				skip:        func(it *reviewItem) error { return c.SkipExternalGame(ctx, p.Key, it.id, false) },
				matchedVerb: "matched",
				matchFailed: func(err error) string { return fmt.Sprintf("match error: %v%s", err, matchErrHint(err)) },
			}.run(cmd.InOrStdin(), out, pending)
			return nil
		},
	}
}

// matchErrHint returns the orphan-action hint for the server's orphan 409
// only; any other match error (e.g. "a sync is still working on this game")
// gets none.
func matchErrHint(err error) string {
	var he *cliclient.HTTPError
	if errors.As(err, &he) && strings.HasPrefix(he.Message, "orphan_action required") {
		return " (use 'sync resolve --orphan-action' to handle this)"
	}
	return ""
}
