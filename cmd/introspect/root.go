package introspect

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/vasu1124/introspect/pkg/config"
	"github.com/vasu1124/introspect/pkg/logger"
)

const (
	// The name of the viper config file
	defaultConfigFilename = ".introspect"

	// The environment variable prefix of all environment variables bound to our command line flags.
	envPrefix = "INTROSPECTENV"
)

var cfgFile string

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "introspect",
	Short: "introspect your Kubernetes environment",
	Long:  `introspect demonstrates a containerised application in Kubernetes`,
	// Runs before every subcommand, after the command line has been parsed.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		bindFlags(cmd)
		// Re-create the logger now that --log-level / --development are known.
		logger.InitZap()
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	// "introspect" with no subcommand behaves like "introspect server".
	cmd, _, err := rootCmd.Find(os.Args[1:])
	if err == nil && cmd.Use == rootCmd.Use && cmd.Flags().Parse(os.Args[1:]) != pflag.ErrHelp {
		args := append([]string{serverCmd.Use}, os.Args[1:]...)
		rootCmd.SetArgs(args)
	}

	cobra.CheckErr(rootCmd.Execute())
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is ./"+defaultConfigFilename+".yaml)")
	rootCmd.PersistentFlags().BoolVar(&config.Default.Development, "development", config.Default.Development, "Log development or production (default) mode; also reloads HTML templates on every request")
	rootCmd.PersistentFlags().StringVar(&config.Default.LogLevel, "log-level", config.Default.LogLevel, "Log level to configure the verbosity of logging [debug|info|warn|error|fatal|panic]")
}

// initConfig reads in config file and ENV variables if set.
func initConfig() {
	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		viper.AddConfigPath(".")
		viper.SetConfigType("yaml")
		viper.SetConfigName(defaultConfigFilename)
	}

	viper.SetEnvPrefix(envPrefix)
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()

	// If a config file is found, read it in.
	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}

// bindFlags copies values from the config file / environment into every flag
// the user did not set explicitly on the command line.
// cmd.Flags() includes the persistent flags inherited from rootCmd.
func bindFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if !f.Changed && viper.IsSet(f.Name) {
			val := viper.Get(f.Name)
			_ = cmd.Flags().Set(f.Name, fmt.Sprintf("%v", val))
		}
	})
}
