package shop

import "mime"

func init() {
	if err := mime.AddExtensionType(".tea", "text/tea"); err != nil {
		panic(err)
	}
}
