package ourahttp

import "fmt"

type StatusError int

func (e StatusError) Error() string {
	return fmt.Sprintf("HTTP %d", e)
}
