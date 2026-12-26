// Command relayctl talks to a running relay.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"example.com/relay/internal/config"
	"example.com/relay/internal/profile"
)

var root = &cobra.Command{Use: "relayctl"}

// limit is filled by a flag and by nothing else, and nobody looks at it.
var limit string

var sendCmd = &cobra.Command{Use: "send", Run: func(cmd *cobra.Command, args []string) {
	to, _ := cmd.Flags().GetString("to")
	count, _ := cmd.Flags().GetInt("count")
	fmt.Println(to, count, chosen(cmd, "plain", "fancy"), isOff(cmd, "wait"), given(cmd))
}}

// listCmd has a flag count too, and never asks for it.
var listCmd = &cobra.Command{Use: "list", Run: func(cmd *cobra.Command, args []string) {
	if cmd.Flags().Changed("all") {
		fmt.Println("all of it")
	}
}}

func init() {
	root.PersistentFlags().Bool("json", false, "write JSON")
	root.Flags().Bool("help", false, "a text of our own for the flag of cobra")

	sendCmd.Flags().String("to", "", "who gets the mail")
	sendCmd.Flags().Int("count", 1, "how often to send it")
	sendCmd.Flags().Bool("urgent", false, "send it at once")
	sendCmd.Flags().Bool("plain", false, "send text")
	sendCmd.Flags().Bool("fancy", false, "send HTML")
	sendCmd.Flags().Bool("no-wait", false, "do not wait for the answer")
	sendCmd.Flags().Bool("sign", false, "sign it (deprecated)")
	sendCmd.Flags().Bool("seal", false, "seal it")
	_ = sendCmd.Flags().MarkDeprecated("seal", "mail is always sealed")
	sendCmd.Flags().Bool("eapi", false, "use the new way, which is the only one")
	_ = sendCmd.Flags().MarkHidden("eapi")

	listCmd.Flags().Int("count", 10, "how many to show")
	listCmd.Flags().Bool("all", false, "show all")
	listCmd.Flags().Bool("short", false, "one line for each")
	listCmd.Flags().Bool("long", false, "several lines for each")
	listCmd.MarkFlagsMutuallyExclusive("short", "long")
	// Lists are always sorted. The flag is there for compatibility.
	listCmd.Flags().Bool("sorted", false, "sort the list")
	listCmd.Flags().StringVar(&limit, "limit", "", "stop at this mail")

	root.AddCommand(sendCmd, listCmd, checkCommand())
}

func checkCommand() *cobra.Command {
	var quiet, strict bool
	cmd := &cobra.Command{Use: "check", Run: func(cmd *cobra.Command, args []string) {
		if strict {
			fmt.Println("strict")
		}
	}}
	cmd.Flags().BoolVar(&quiet, "quiet", false, "print nothing")
	cmd.Flags().BoolVar(&strict, "strict", false, "do not let anything pass")
	return cmd
}

// chosen finds the flag that is set among some.
func chosen(cmd *cobra.Command, names ...string) string {
	for _, name := range names {
		if on, _ := cmd.Flags().GetBool(name); on {
			return name
		}
	}
	return ""
}

func isOff(cmd *cobra.Command, name string) bool { return chosen(cmd, "no-"+name) != "" }

// given lists the flags that are set. To name them and their types is no use of what they say.
func given(cmd *cobra.Command) (names []string) {
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if cmd.Flags().Lookup(f.Name) != nil {
			names = append(names, f.Name+" "+f.Value.Type())
		}
	})
	return names
}

func main() {
	if on, _ := root.PersistentFlags().GetBool("json"); on {
		fmt.Println("{}")
	}
	p, err := profile.Load("profile.yaml")
	if err != nil {
		os.Exit(1)
	}
	fmt.Println(p.Name, config.Theme())
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
