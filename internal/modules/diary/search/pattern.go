package search

import "strings"

var likeEscaper = strings.NewReplacer(
	"!", "!!",
	"%", "!%",
	"_", "!_",
)

// ContainsPattern creates a literal substring
// pattern for use with SQL LIKE and ESCAPE '!'.
func ContainsPattern(value string) string {
	return "%" + likeEscaper.Replace(value) + "%"
}
