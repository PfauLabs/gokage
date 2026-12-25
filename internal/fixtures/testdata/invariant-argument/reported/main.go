// Command post sends mail.
package main

import (
	"log"
	"os"

	"example.com/post/hooks"
	"example.com/post/internal/mail"
	"example.com/post/text"
)

func main() {
	c := &mail.Client{Out: os.Stdout}
	log.Print(mail.Clamp(len(os.Args), 0, 3), mail.Clamp(len(os.Args), 0, 5))
	mail.Notify(c, mail.Closed{})
	mail.Notify(c, mail.Closed{})
	hooks.Run("a")
	hooks.Run("b")
	log.Print(text.Cut("a", false), text.Cut("b", false))
	for _, to := range os.Args[1:] {
		if err := mail.Send(c, to, "hello", false); err != nil {
			log.Print(err)
		}
		if err := mail.Send(c, to, "again", false); err != nil {
			log.Print(err)
		}
		mail.Preview(c, to, nil)
		mail.Preview(c, "copy of "+to, nil)
		mail.Trace(c, "sent")
		mail.Trace(c, to)
		mail.Header(c, "To", to)
		mail.Header(c, "To", "me")
		mail.Pad(c, mail.Narrow)
		mail.Pad(c, mail.Narrow)
		c.SetLoud(true)
		c.SetLoud(true)
		mail.Thread(c, []string{to, "me"}, "")
		mail.Quote(c, to, 0)
		mail.Quote(c, "me", 2)
		mail.Limit(c, mail.Bounds{})
		mail.Limit(c, mail.Bounds{})
		mail.PrintPage(c, to, false)
		mail.PrintPage(c, to, false)
		mail.PrintFullPage(c, to, false)
		mail.PrintFullPage(c, to, to == "me")
		mail.Skip(c, to, 0)
		mail.Skip(c, "a\nb", 0)
		mail.Indent(c, to, 0)
		mail.Indent(c, "me", 0)
	}
}
