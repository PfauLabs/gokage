module example.com/relay

go 1.24

require (
	github.com/alecthomas/kingpin/v2 v2.0.0
	github.com/spf13/cobra v1.0.0
	github.com/spf13/pflag v1.0.0
	github.com/spf13/viper v1.0.0
	github.com/urfave/cli/v2 v2.0.0
	gopkg.in/yaml.v3 v3.0.0
)

replace (
	github.com/alecthomas/kingpin/v2 => ./lib/kingpin
	github.com/spf13/cobra => ./lib/cobra
	github.com/spf13/pflag => ./lib/pflag
	github.com/spf13/viper => ./lib/viper
	github.com/urfave/cli/v2 => ./lib/cli
	gopkg.in/yaml.v3 => ./lib/yaml
)
