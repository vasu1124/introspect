package introspect

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/config"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/server"
	"github.com/vasu1124/introspect/pkg/version"
)

// serverCmd represents the server command
var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "(default) run introspect server",
	Run: func(cmd *cobra.Command, args []string) {
		v := version.Get()
		logger.Log.Info("[introspect] Version",
			"Version", v.GitVersion,
			"Commit", v.GitCommit,
			"TreeState", v.GitTreeState,
			"BuildDate", v.BuildDate,
			"GoVersion", v.GoVersion,
			"Compiler", v.Compiler,
			"Platform", v.Platform,
		)

		assets.Reload = config.Default.Development

		// ctx is cancelled on Ctrl-C (SIGINT) or when Kubernetes stops the pod (SIGTERM).
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		// Exit with an error if we cannot listen, so Kubernetes (or you) notices.
		if err := server.New(config.Default, server.BuildHandlers()...).Run(ctx); err != nil {
			logger.Log.Error(err, "[introspect] server failed")
			os.Exit(1)
		}
	},
}

func init() {
	rootCmd.AddCommand(serverCmd)

	serverCmd.Flags().IntVarP(&config.Default.Port, "port", "p", config.Default.Port, "http port")
	serverCmd.Flags().IntVarP(&config.Default.SecurePort, "secure-port", "s", config.Default.SecurePort, "https port")
}
