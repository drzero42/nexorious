package main

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/drzero42/nexorious/internal/clientops"
	"github.com/drzero42/nexorious/internal/cliui"
)

func newPoolCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "pool", Short: "Manage play-planning pools"}
	cmd.AddCommand(newPoolListCmd(), newPoolShowCmd(), newPoolCreateCmd(), newPoolEditCmd(), newPoolRmCmd(),
		newPoolAddCmd(), newPoolRemoveCmd(), newPoolQueueCmd(), newPoolReorderCmd())
	return cmd
}

// resolvePoolRef resolves a pool by id (UUID) or name (case-insensitive) via
// the pool list (chooseMatch).
func resolvePoolRef(cmd *cobra.Command, c *cliclient.Client, key, ref string) (*cliclient.PoolListItem, error) {
	pools, err := clientops.FindPoolsByRef(cmd.Context(), c, key, ref)
	if err != nil {
		return nil, err
	}
	return chooseMatch(cmd, ref, pools, matchText[cliclient.PoolListItem]{
		none:   "no pool named %q",
		noun:   "pools",
		rerun:  "an id",
		listed: func(p *cliclient.PoolListItem) string { return p.ID + "  " + p.Name },
		picked: func(p *cliclient.PoolListItem) string { return p.Name },
		prompt: "Select a pool",
	})
}

func newPoolListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List your pools",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			p, _, err := resolveProfile(cmd)
			if err != nil {
				return err
			}
			pools, err := cliclient.New(p.URL).ListPools(cmd.Context(), p.Key)
			if err != nil {
				return fmt.Errorf("list pools failed: %w", err)
			}
			if flagBool(cmd, "json") {
				return cliui.EncodeJSON(out, pools)
			}
			if flagBool(cmd, "quiet") {
				for i := range pools {
					fmt.Fprintln(out, pools[i].ID)
				}
				return nil
			}
			if len(pools) == 0 {
				fmt.Fprintln(out, "No pools.")
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tNAME\tPOS\tQUEUE\tCANDIDATES\tFILTER")
			for i := range pools {
				pl := &pools[i]
				fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%t\n", pl.ID, pl.Name, pl.Position, pl.QueueCount, pl.CandidateCount, pl.HasFilter)
			}
			return tw.Flush()
		},
	}
}

func newPoolShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <ref>",
		Short: "Show a pool's queue and candidates",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			p, _, err := resolveProfile(cmd)
			if err != nil {
				return err
			}
			c := cliclient.New(p.URL)
			ref, err := resolvePoolRef(cmd, c, p.Key, args[0])
			if err != nil {
				return err
			}
			detail, err := c.GetPool(cmd.Context(), p.Key, ref.ID)
			if err != nil {
				return fmt.Errorf("get pool failed: %w", err)
			}
			if flagBool(cmd, "json") {
				return cliui.EncodeJSON(out, detail)
			}
			fmt.Fprintf(out, "%s\n  id:     %s\n  filter: %t\n\n", detail.Name, detail.ID, detail.HasFilter)
			fmt.Fprintln(out, "QUEUE:")
			if len(detail.Queue) == 0 {
				fmt.Fprintln(out, "  (empty)")
			}
			for i := range detail.Queue {
				u := &detail.Queue[i]
				fmt.Fprintf(out, "  %2d. %s  [%s]\n", i+1, u.Title(), statusOf(u))
			}
			fmt.Fprintln(out, "\nCANDIDATES:")
			if len(detail.Candidates) == 0 {
				fmt.Fprintln(out, "  (none)")
			}
			for i := range detail.Candidates {
				u := &detail.Candidates[i]
				fmt.Fprintf(out, "  - %s  [%s]\n", u.Title(), statusOf(u))
			}
			return nil
		},
	}
}
