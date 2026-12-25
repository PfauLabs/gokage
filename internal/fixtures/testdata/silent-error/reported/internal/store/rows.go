package store

import (
	"archive/zip"
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// titles stops at a broken connection and calls the rest of the table missing. A row that does
// not fit is left out.
func titles(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT title FROM notes")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			continue
		}
		out = append(out, title)
	}
	return out, nil
}

// authors asks.
func authors(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT author FROM notes")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var author string
		if err := rows.Scan(&author); err != nil {
			return nil, err
		}
		out = append(out, author)
	}
	return out, rows.Err()
}

// lines reads a text that is in memory already.
func lines(text string) ([]string, error) {
	var out []string
	in := bufio.NewScanner(strings.NewReader(text))
	for in.Scan() {
		out = append(out, in.Text())
	}
	return out, nil
}

// first gives an error whenever it finds nothing.
func first(r io.Reader) (string, error) {
	in := bufio.NewScanner(r)
	for in.Scan() {
		if in.Text() != "" {
			return in.Text(), nil
		}
	}
	return "", errors.New("no line")
}

// show has nobody to tell.
func show(r io.Reader) {
	in := bufio.NewScanner(r)
	for in.Scan() {
		fmt.Println(in.Text())
	}
}

// export writes an archive, whose end is written by Close.
func export(name string, titles []string) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	archive := zip.NewWriter(f)
	defer archive.Close()
	for _, title := range titles {
		if _, err := archive.Create(title); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	db, err := sql.Open("notes", "")
	if err != nil {
		return
	}
	a, err := titles(db)
	b, other := authors(db)
	c, third := lines("a")
	d, last := first(os.Stdin)
	show(os.Stdin)
	println(len(a), len(b), len(c), d, err == nil, other == nil, third == nil, last == nil, export("a.zip", a) == nil)
}
