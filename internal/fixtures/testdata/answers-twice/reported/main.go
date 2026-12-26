// Command web answers requests. set forgets to return after it has told that the method is wrong,
// and so does rename, with a function of the project. get returns, and health sends the status before
// the body.
package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/set", set)
	http.HandleFunc("/rename", rename)
	http.HandleFunc("/get", get)
	http.HandleFunc("/health", health)
	if err := http.ListenAndServe(":8080", nil); err != nil {
		fmt.Println(err)
	}
}

func set(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
	}
	if err := store(r.FormValue("name")); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func rename(w http.ResponseWriter, r *http.Request) {
	if err := store(r.FormValue("to")); err != nil {
		writeError(w, err)
	}
	writeOK(w)
}

func get(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	writeOK(w)
}

func health(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("full") != "" {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	writeOK(w)
}

func writeError(w http.ResponseWriter, err error) {
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func writeOK(w http.ResponseWriter) { fmt.Fprintln(w, "ok") }

func store(name string) error {
	if name == "" {
		return fmt.Errorf("no name")
	}
	return nil
}
