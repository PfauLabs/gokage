// Command ferry takes files from one place to another.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	from := flag.String("from", ".", "where the files are")
	flag.Bool("keep-going", false, "go on after a failure (deprecated)")
	cache := flag.Bool("cache", true, "remember what is there")
	for _, side := range []string{"left", "right"} {
		flag.String("log-"+side, "", "where to write what happens there")
	}
	flag.Parse()
	fmt.Println(*from, *cache, os.Getenv("FERRY_TOKEN"), os.Getenv("FERRY_DB_"+"HOST"), os.Getenv("FERRY_PORT"), os.Getenv("FERRY_LOG"))
}
