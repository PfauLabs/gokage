// Package v1 is the first version of the interface. It must not change when v2 does.
package v1

import (
	"net/url"
	"strconv"
)

// Path is where an item lives.
func Path(name string, page int) string {
	path := "/items/" + url.PathEscape(name)
	if page > 1 {
		path += "?page=" + strconv.Itoa(page)
	}
	if page < 0 {
		path += "?page=last"
	}
	return path
}
