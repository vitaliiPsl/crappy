package tools

import "regexp"

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func ValidName(name string) bool {
	return namePattern.MatchString(name)
}
