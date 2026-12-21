package cli

import (
	"fmt"

	"nikki-proxy-switcher/internal/tui"

	"github.com/spf13/cobra"

	"nikki-proxy-switcher/internal/app"
	"nikki-proxy-switcher/internal/config"
)

func New(version string) *cobra.Command {
	var path, output string
	fetch := func(cmd *cobra.Command, _ []string) error {
		file, err := app.Fetch(cmd.Context(), path, output)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), file)
		return err
	}
	root := &cobra.Command{
		Use: "nikki-proxy-switcher", Short: "Manage subscription proxies and an existing Nikki profile",
		Long:    "Manage subscription proxies and an existing Nikki profile. With no command, open the terminal interface.\n" + config.SubscriptionURLEnv + " overrides subscription.url.",
		Version: version, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			a, e := app.Open(path)
			if e != nil {
				return e
			}
			return tui.Run(cmd.Context(), a, version)
		},
		SilenceErrors: true, SilenceUsage: true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.SetVersionTemplate("nikki-proxy-switcher {{.Version}}\n")
	root.PersistentFlags().StringVar(&path, "config", config.DefaultPath, "path to YAML configuration")
	download := &cobra.Command{Use: "fetch", Short: "Download and validate a subscription", Args: cobra.NoArgs, RunE: fetch}
	download.Flags().StringVarP(&output, "output", "o", "", "new file path (default subscription-YYYYMMDD-HHMMSS.yaml)")
	root.AddCommand(&cobra.Command{Use: "list", Short: "List cached proxies", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		a, err := app.Open(path)
		if err != nil {
			return err
		}
		c, err := a.Catalog()
		if err != nil {
			return err
		}
		for _, p := range c.Items {
			fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s:%d\t%.12s\n", p.Name, p.Type, p.Server, p.Port, p.Fingerprint)
		}
		return nil
	}})
	root.AddCommand(testCommand(&path))
	root.AddCommand(routerCommands(&path)...)
	root.AddCommand(download, &cobra.Command{
		Use: "init", Short: "Create a private configuration template", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			file, err := app.Init(path)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Created %s\nSet subscription.url or export %s, then run fetch.\n", file, config.SubscriptionURLEnv)
			return err
		},
	}, &cobra.Command{
		Use: "version", Short: "Print the application version", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), root.Name(), version)
			return err
		},
	})
	return root
}
