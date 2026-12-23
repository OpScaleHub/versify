// Package commit defines the raw commit representation shared by the git and
// conventional commit packages.
package commit

import "strings"

// Commit holds the information Versify needs from a single Git commit.
type Commit struct {
	Hash    string
	Subject string
	Body    string
}

// Message returns the subject and body joined as a conventional commit message.
func (c Commit) Message() string {
	body := strings.TrimSpace(c.Body)
	if body == "" {
		return c.Subject
	}
	return c.Subject + "\n\n" + body
}
