package main

import (
	"bufio"
	"fmt"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/cliui"
)

func newImportReviewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "review <job-id>",
		Short: "Interactively resolve a job's items that need review",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !interactive(cmd) {
				return fmt.Errorf("review is interactive; use 'import resolve'/'import skip' off a terminal")
			}
			out := cmd.OutOrStdout()
			p, _, err := resolveProfile(cmd)
			if err != nil {
				return err
			}
			c := cliclient.New(p.URL)
			// Fetch every page of pending_review items up front so a review
			// session is never silently capped at the server's per-page default.
			var items []cliclient.JobItem
			for pageNum := 1; ; pageNum++ {
				params := url.Values{}
				params.Set("status", "pending_review")
				params.Set("per_page", "100")
				params.Set("page", strconv.Itoa(pageNum))
				page, err := c.GetJobItems(cmd.Context(), p.Key, args[0], params)
				if err != nil {
					return fmt.Errorf("get job items failed: %w", err)
				}
				items = append(items, page.Items...)
				if pageNum >= page.TotalPages || len(page.Items) == 0 {
					break
				}
			}
			if len(items) == 0 {
				fmt.Fprintln(out, "Nothing to review.")
				return nil
			}
			reviewItems := make([]reviewItem, len(items))
			for i, it := range items {
				reviewItems[i] = reviewItem{id: it.ID, title: it.SourceTitle}
			}
			ctx := cmd.Context()
			review{
				search:      searchIGDB(ctx, c, p.Key),
				match:       func(it *reviewItem, igdbID int) error { return c.ResolveJobItem(ctx, p.Key, it.id, igdbID) },
				skip:        func(it *reviewItem) error { return c.SkipJobItem(ctx, p.Key, it.id) },
				matchedVerb: "resolved",
				matchFailed: func(err error) string { return fmt.Sprintf("resolve error: %v", err) },
			}.run(cmd.InOrStdin(), out, reviewItems)
			return nil
		},
	}
}

func newImportResolveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resolve <item-id>",
		Short: "Resolve a job item by setting its IGDB game",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			igdbID, err := cmd.Flags().GetInt("igdb-id")
			if err != nil {
				return err
			}
			if igdbID <= 0 {
				return fmt.Errorf("--igdb-id is required")
			}
			p, _, err := resolveProfile(cmd)
			if err != nil {
				return err
			}
			if err := cliclient.New(p.URL).ResolveJobItem(cmd.Context(), p.Key, args[0], igdbID); err != nil {
				return fmt.Errorf("resolve failed: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "resolved %s -> igdb %d\n", args[0], igdbID)
			return nil
		},
	}
	cmd.Flags().Int("igdb-id", 0, "IGDB game ID to assign")
	return cmd
}

func newImportSkipCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "skip <item-id>",
		Short: "Mark a job item as skipped",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			in := bufio.NewReader(cmd.InOrStdin())
			ok, err := cliui.Confirm(in, out, fmt.Sprintf("Skip item %s?", args[0]), flagBool(cmd, "yes"))
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(out, "Aborted.")
				return nil
			}
			p, _, err := resolveProfile(cmd)
			if err != nil {
				return err
			}
			if err := cliclient.New(p.URL).SkipJobItem(cmd.Context(), p.Key, args[0]); err != nil {
				return fmt.Errorf("skip failed: %w", err)
			}
			fmt.Fprintf(out, "skipped %s\n", args[0])
			return nil
		},
	}
}
