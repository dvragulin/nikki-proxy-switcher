package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"nikki-proxy-switcher/internal/app"
)

func routerCommands(path *string) []*cobra.Command {
	type action func(context.Context, *app.App, string) (string, error)
	makeCmd := func(use, short string, args cobra.PositionalArgs, run action) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Args: args, RunE: func(cmd *cobra.Command, args []string) error {
			a, e := app.Open(*path)
			if e != nil {
				return e
			}
			name := ""
			if len(args) > 0 {
				name = args[0]
			}
			result, e := run(cmd.Context(), a, name)
			if result != "" {
				fmt.Fprintln(cmd.OutOrStdout(), result)
			}
			return e
		}}
	}
	var dry bool
	apply := makeCmd("apply name", "Replace the managed proxy and restart Nikki", cobra.ExactArgs(1), func(ctx context.Context, a *app.App, name string) (string, error) { return a.Apply(ctx, name, dry) })
	apply.Flags().BoolVar(&dry, "dry-run", false, "read and compare only")
	return []*cobra.Command{apply,
		makeCmd("status", "Read the service state and current proxy", cobra.NoArgs, func(ctx context.Context, a *app.App, _ string) (string, error) {
			c, _ := a.Catalog()
			s, e := a.Nikki().Status(ctx, c)
			return s.String(), e
		}),
		makeCmd("backups", "List remote backups, newest first", cobra.NoArgs, func(ctx context.Context, a *app.App, _ string) (string, error) {
			names, e := a.Nikki().Backups(ctx)
			return strings.Join(names, "\n"), e
		}),
		makeCmd("rollback [filename]", "Restore a remote backup and restart Nikki", cobra.MaximumNArgs(1), func(ctx context.Context, a *app.App, id string) (string, error) { return a.Nikki().Rollback(ctx, id) }),
	}
}
