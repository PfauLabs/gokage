// Package client is a library. Its users reach some methods without a public name for the type:
// through a result, an embedded struct or an alias.
package client

import (
	"fmt"

	"example.com/client/internal/session"
)

type client struct{ url string }

// New gives a type that has no public name.
func New(url string) *client { return &client{url: url} }

// Do is called by users.
func (c *client) Do() { fmt.Println(c.url) }

// retry is not.
func (c *client) retry() { c.Do() }

type base struct{ id int }

// ID is a method of every User.
func (b *base) ID() int { return b.id }

// User brings the methods of base along.
type User struct{ base }

// Session has all its methods in an internal package.
type Session = session.Session

// Open hands out an internal type.
func Open() (*session.Handle, error) { return &session.Handle{}, nil }
