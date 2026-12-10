package models

// Response is the envelope every Oura list endpoint returns.
type Response[T any] struct {
	Data      []T    `json:"data"`
	NextToken string `json:"next_token"`
}
