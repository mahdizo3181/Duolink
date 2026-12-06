// Package tui is Duolink's terminal UI theme (not BackPack):
// teal numbers, amber accents, slate text. No third-party deps.
package tui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Teal   = "\033[36m"
	Amber  = "\033[33m"
	Slate  = "\033[37m"
	Muted  = "\033[90m"
	Coral  = "\033[91m"
	Mint   = "\033[92m"
)

var reader = bufio.NewReader(os.Stdin)

func SetInput(r io.Reader) (restore func()) {
	prev := reader
	reader = bufio.NewReader(r)
	return func() { reader = prev }
}

func colorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func Color(code, s string) string {
	if !colorEnabled() {
		return s
	}
	return code + s + Reset
}

func Clear() {
	fmt.Print("\033[H\033[2J")
}

func Rule() {
	fmt.Println(Color(Muted, "  · · · · · · · · · · · · · · · · · · · · · · · · · ·"))
}

func Logo(version string) {
	// Compact mark: two nodes + link (not a giant block-letter banner).
	fmt.Println(Color(Teal, "     ╭──╮")+Color(Amber, "━━━━")+Color(Slate, "╭──────╮"))
	fmt.Println(Color(Teal, "     │IR│")+Color(Amber, "    ")+Color(Slate, "│kharej│"))
	fmt.Println(Color(Teal, "     ╰──╯")+Color(Amber, "    ")+Color(Slate, "╰──────╯"))
	fmt.Printf("     %s  %s\n", Color(Bold+Teal, "DUOLINK"), Color(Amber, "v"+version))
	fmt.Println(Color(Muted, "     split uplink · split downlink · your pair"))
}

func Info(s string)    { fmt.Println(Color(Slate, s)) }
func Success(s string) { fmt.Println(Color(Bold+Teal, s)) }
func Warn(s string)    { fmt.Println(Color(Muted, s)) }
func Error(s string)   { fmt.Println(Color(Bold+Coral, s)) }
func OK(s string)      { fmt.Println(Color(Mint, "✓ "+s)) }

func MenuItem(n int, title, desc string) {
	num := Color(Bold+Teal, fmt.Sprintf("  %2d ·", n))
	title = Color(Bold+Slate, fmt.Sprintf(" %-16s", title))
	if desc == "" {
		fmt.Printf("%s%s\n", num, title)
		return
	}
	fmt.Printf("%s%s %s\n", num, title, Color(Muted, "— "+desc))
}

func Prompt(label string) string {
	v, _ := PromptOrEnd(label)
	return v
}

func PromptOrEnd(label string) (string, bool) {
	fmt.Print(Color(Amber, "› "), Color(Slate, label))
	line, err := reader.ReadString('\n')
	trimmed := strings.TrimSpace(line)
	if err != nil && trimmed == "" {
		return "", false
	}
	return trimmed, true
}

func PromptDefault(label, def string) string {
	if def != "" {
		label = fmt.Sprintf("%s [%s]: ", strings.TrimRight(label, ": "), def)
	} else {
		label = strings.TrimRight(label, ": ") + ": "
	}
	v := Prompt(label)
	if v == "" {
		return def
	}
	return v
}

func PressEnter() {
	fmt.Print(Color(Muted, "  (Enter) "))
	_, _ = reader.ReadString('\n')
}
