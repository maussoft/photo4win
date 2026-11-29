// Package photo is what photo4win knows about pictures apart from showing
// them: which files of a folder are pictures and in what order, the size at
// which a picture fits in the window and the way the camera was held. No
// user interface, tested on any platform.
package photo

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// List returns the names of the files in a folder that have one of the
// extensions (lower case, with the dot), in the order of Compare.
func List(dir string, exts []string) []string {
	entries, _ := os.ReadDir(dir) // after an error: what could be read
	type file struct{ name, key string }
	var files []file
	for _, e := range entries {
		if !e.IsDir() && slices.Contains(exts, strings.ToLower(filepath.Ext(e.Name()))) {
			files = append(files, file{e.Name(), strings.ToLower(e.Name())})
		}
	}
	slices.SortFunc(files, func(a, b file) int {
		return cmp.Or(natural(a.key, b.key), strings.Compare(a.name, b.name))
	})
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.name
	}
	return names
}

// Compare orders file names much like Explorer does: without regard to case
// and with numbers by their value, so that "img9.jpg" comes before
// "img10.jpg".
func Compare(a, b string) int {
	return cmp.Or(natural(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}

func natural(a, b string) int {
	for a != "" && b != "" {
		if isDigit(a[0]) && isDigit(b[0]) {
			x, restA := number(a)
			y, restB := number(b)
			if len(x) != len(y) { // more digits is a larger number
				return cmp.Compare(len(x), len(y))
			}
			if x != y {
				return strings.Compare(x, y)
			}
			a, b = restA, restB
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// number cuts the number that a string starts with, without its leading
// zeros, from the rest.
func number(s string) (digits, rest string) {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return strings.TrimLeft(s[:n], "0"), s[n:]
}

// Index returns the place of a name in a list that List made, and whether
// it is there. A name that is not there gets the place where it would be.
// Upper and lower case are the same, as they are in a Windows folder.
func Index(names []string, name string) (int, bool) {
	for i, n := range names {
		if strings.EqualFold(n, name) {
			return i, true
		}
	}
	return sort.Search(len(names), func(i int) bool { return Compare(names[i], name) > 0 }), false
}

// Step returns the name that is delta places after name, or before it when
// delta is negative. After the last name comes the first one again. A name
// that is not in the list, such as the one of a file that was deleted,
// counts as the gap where it would be.
func Step(names []string, name string, delta int) string {
	n := len(names)
	if n == 0 {
		return ""
	}
	i, found := Index(names, name)
	if !found && delta > 0 {
		i-- // the first step forward leaves the gap
	}
	return names[((i+delta)%n+n)%n]
}
