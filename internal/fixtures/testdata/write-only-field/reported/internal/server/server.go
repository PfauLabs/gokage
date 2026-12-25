// Package server answers.
package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"example.com/serve/stats"
)

// Server is an http.Handler.
type Server struct {
	name    string
	retries int       // set and never read
	started time.Time // written twice, never read. TODO: use a clock that tests can set
	hits    int
	mu      sync.Mutex
	seen    map[string]bool // filled here and read through the map that shared returns
	view    view
	last    key
	Mode    string // encoding/json could see it if a Server became an any
}

// key is compared as a whole.
type key struct {
	path string
	day  int
}

// view is printed as a whole.
type view struct{ Color string }

// reply is encoded.
type reply struct {
	Text string
	Code int
}

// New makes a server.
func New(name string, retries int) *Server {
	s := &Server{name: name, retries: retries, started: time.Now(), seen: shared(), view: view{Color: "red"}, Mode: "fast"}
	log.Print(stats.CountAll(stats.Options{Trim: true, Skip: name}, name, "a"))
	return s
}

var all = map[string]bool{}

func shared() map[string]bool { return all }

// Name is the name.
func (s *Server) Name() string { return s.name }

// Key tells whether the path was seen today.
func (s *Server) Key(path string) bool {
	k := key{path: path, day: time.Now().YearDay()}
	same := k == s.last
	s.last = k
	return same
}

// Label prints the view.
func (s *Server) Label() string { return fmt.Sprint(s.view) }

// ServeHTTP counts and answers.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits++
	s.seen[strings.ToLower(r.URL.Path)] = true
	s.started = time.Now()
	if err := json.NewEncoder(w).Encode(reply{Text: "hello", Code: s.hits + len(all)}); err != nil {
		log.Print(err)
	}
}
