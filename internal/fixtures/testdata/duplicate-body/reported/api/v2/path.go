// Package v2 is the second version.
package v2

import (
	"net/url"
	"strconv"
)

// Path has not changed yet.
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
