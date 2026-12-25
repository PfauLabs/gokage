// Package viper has the part of the real one that the example needs.
package viper

// Viper keeps settings by their names.
type Viper struct{ values map[string]any }

// New makes one.
func New() *Viper { return &Viper{values: map[string]any{}} }

// SetDefault is used where the file says nothing.
func (v *Viper) SetDefault(key string, value any) { v.values[key] = value }

// BindEnv takes a setting from the environment.
func (v *Viper) BindEnv(input ...string) error { return nil }

// GetString gives a setting.
func (v *Viper) GetString(key string) string {
	s, _ := v.values[key].(string)
	return s
}

// AllSettings gives everything.
func (v *Viper) AllSettings() map[string]any { return v.values }

// BindPFlags makes a setting of each flag.
func (v *Viper) BindPFlags(flags any) error { return nil }
