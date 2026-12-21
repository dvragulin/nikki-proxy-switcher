package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"nikki-proxy-switcher/internal/app"
	hc "nikki-proxy-switcher/internal/healthcheck"
)

func testCommand(path *string) *cobra.Command {
	var all bool
	cmd := &cobra.Command{Use: "test [name]", Short: "Measure one cached proxy or all proxies locally", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if (all && len(args) != 0) || (!all && (len(args) != 1 || args[0] == "")) {
				return errors.New("choose one proxy name or --all")
			}
			name := ""
			if !all {
				name = args[0]
			}
			a, err := app.Open(*path)
			if err != nil {
				return err
			}
			c, err := a.Catalog()
			if err != nil {
				return err
			}
			failed := 0
			err = a.Test(cmd.Context(), c, name, func(r hc.TestResult) {
				if !r.Final() {
					return
				}
				if r.Status != hc.StatusSuccess {
					failed++
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", r.ProxyName, r.String())
			})
			if err != nil {
				return err
			}
			if failed > 0 {
				return fmt.Errorf("%d checks failed", failed)
			}
			return nil
		}}
	cmd.Flags().BoolVar(&all, "all", false, "check all cached proxies")
	return cmd
}
