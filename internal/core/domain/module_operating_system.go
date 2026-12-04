package domain

import "strings"

// OperatingSystem is the operating system installed on a device: the payload
// of a ModuleOperatingSystem module. Every field may be empty.
type OperatingSystem struct {
	Name    string
	Version string
	// Branch is the release branch or channel, such as "stable" or "LTS".
	Branch string
}

// String describes o in one line, for the audit log.
func (o OperatingSystem) String() string {
	s := strings.TrimSpace(o.Name + " " + o.Version)
	if o.Branch != "" {
		s = strings.TrimSpace(s + " (" + o.Branch + ")")
	}

	return s
}

// OperatingSystemParams is unvalidated input for an operating system module.
type OperatingSystemParams struct {
	Name    string
	Version string
	Branch  string
}

func checkOperatingSystem(f fieldErrors, field string, p OperatingSystemParams) OperatingSystem {
	return OperatingSystem{
		Name:    checkOptionalText(f, field+".name", p.Name, maxShortTextRunes),
		Version: checkOptionalText(f, field+".version", p.Version, maxShortTextRunes),
		Branch:  checkOptionalText(f, field+".branch", p.Branch, maxShortTextRunes),
	}
}
