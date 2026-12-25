// Package text helps with strings. Other modules import it, so Has has to stay.
package text

// Has tells whether a word is in the list.
func Has(words []string, word string) bool {
	for _, w := range words {
		if w == word {
			return true
		}
	}
	return false
}

// Find gives the place of a word that Has would find, and is not known outside.
func Find(words []string, word string) int {
	return find(words, word)
}

func find(words []string, word string) int {
	for i, w := range words {
		if w == word {
			return i
		}
	}
	return -1
}
