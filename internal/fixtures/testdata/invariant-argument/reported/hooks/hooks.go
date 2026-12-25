// Package hooks runs hooks. Only the settings say that no other repository imports it.
package hooks

import "log"

// Option changes how a hook runs.
type Option func(name string)

// Run runs a hook.
func Run(name string, opts ...Option) {
	if len(opts) > 0 {
		log.Print("options for ", name)
	}
	for _, o := range opts {
		o(name)
	}
	log.Print(name)
}
