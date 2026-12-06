package text

import (
	"fmt"
	"os"
	"strings"
)

const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Cyan   = "\033[36m"
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Red    = "\033[31m"
)

func colorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func Paint(code, s string) string {
	if !colorEnabled() {
		return s
	}
	return code + s + Reset
}

func Title(s string) string   { return Paint(Bold+Cyan, s) }
func OK(s string) string      { return Paint(Green, s) }
func Warn(s string) string    { return Paint(Yellow, s) }
func Err(s string) string     { return Paint(Red, s) }
func Muted(s string) string   { return Paint(Dim, s) }
func Strong(s string) string  { return Paint(Bold, s) }

func Banner(version string) {
	fmt.Printf("%s    %s\n\n", Title("DUOLINK"), version)
}

func Section(title string) {
	fmt.Println(Muted("── " + title + " " + strings.Repeat("─", 24)))
}

func Item(key, label, hint string) {
	if hint == "" {
		fmt.Printf("  [%s]  %s\n", Strong(key), label)
		return
	}
	fmt.Printf("  [%s]  %s\n", Strong(key), label)
	fmt.Printf("         %s\n", Muted(hint))
}

func Fail(err error) {
	fmt.Fprintln(os.Stderr, Err("خطا:"), err)
}
