package menu

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/duolink/duolink/internal/acme"
	"github.com/duolink/duolink/internal/config"
	"github.com/duolink/duolink/internal/initpair"
	"github.com/duolink/duolink/internal/tui"
	"github.com/duolink/duolink/internal/users"
)

const Version = "1.0.0"

// Run starts the interactive menu (BackPack-style layout).
func Run(in *bufio.Reader) error {
	restore := tui.SetInput(in)
	defer restore()

	for {
		tui.Clear()
		tui.Logo(Version)
		tui.Rule()
		printRoleLine()
		printMenu()

		choice, ok := tui.PromptOrEnd("Select an option: ")
		if !ok {
			fmt.Println()
			return nil
		}
		switch choice {
		case "0":
			showStatus()
			tui.PressEnter()
		case "1":
			createPairWizard(in)
		case "2":
			setupIranScreen()
		case "3":
			setupExitScreen()
		case "4":
			manageMenu()
		case "5":
			connectPanelWizard()
		case "6":
			showCapacity()
			tui.PressEnter()
		case "7":
			tlsCertWizard()
		case "10", "q", "Q", "exit":
			tui.Info("Goodbye!")
			return nil
		default:
			tui.Error("Invalid option.")
			tui.PressEnter()
		}
	}
}

func printRoleLine() {
	dir := config.Dir()
	n, err := config.LoadNode(dir)
	if err != nil {
		fmt.Printf("  %s  no node yet · %s\n", tui.Color(tui.Muted, "○"), tui.Color(tui.Muted, dir))
		return
	}
	fmt.Printf("  %s  role=%s  %s\n", tui.Color(tui.Mint, "●"), n.Role, tui.Color(tui.Muted, dir))
}

func printMenu() {
	fmt.Println()
	tui.MenuItem(0, "Status", "live streams and bytes on this node")
	tui.MenuItem(1, "Create pair", "build upload/ + kharej/ folders once")
	tui.MenuItem(2, "Setup Iran", "what to install on the Iran (upload) server")
	tui.MenuItem(3, "Setup kharej", "what to install on the abroad (kharej) server")
	tui.MenuItem(4, "Manage", "users, links, JSON profiles")
	tui.MenuItem(5, "Connect panel", "attach a local VLESS+XHTTP inbound")
	tui.MenuItem(6, "Capacity", "CPU, RAM, file limits")
	tui.MenuItem(7, "TLS cert", "acme.sh · Let's Encrypt for this domain")
	tui.MenuItem(10, "Exit", "")
	fmt.Println()
}

func tlsCertWizard() {
	tui.Clear()
	tui.Logo(Version)
	tui.Rule()
	fmt.Println()
	tui.Success("TLS certificate (acme.sh)")
	tui.Warn("Duolink uses XHTTP + TLS (not Reality). Issue a cert per domain on that server.")
	fmt.Println()
	tui.MenuItem(1, "Issue / renew", "standalone port 80, or webroot")
	tui.MenuItem(2, "List certs", "under /etc/duolink/certs")
	tui.MenuItem(0, "Back", "")
	fmt.Println()
	choice, ok := tui.PromptOrEnd("Select an option: ")
	if !ok || choice == "0" {
		return
	}
	switch choice {
	case "1":
		domain := strings.TrimSpace(tui.Prompt("Domain (A/AAAA → this server): "))
		if domain == "" {
			tui.Error("Domain is required.")
			tui.PressEnter()
			return
		}
		email := strings.TrimSpace(tui.Prompt("Email for expiry notices (optional): "))
		mode := strings.TrimSpace(tui.Prompt("Mode: standalone / webroot [standalone]: "))
		if mode == "" {
			mode = "standalone"
		}
		args := []string{"issue", domain}
		if email != "" {
			args = append(args, "--email", email)
		}
		if strings.EqualFold(mode, "webroot") {
			root := strings.TrimSpace(tui.Prompt("Webroot path: "))
			if root == "" {
				tui.Error("Webroot path is required.")
				tui.PressEnter()
				return
			}
			args = append(args, "--webroot", root)
		}
		fmt.Println()
		if err := acme.Run(args...); err != nil {
			tui.Error(err.Error())
		} else {
			full, key := acme.CertPaths(domain)
			fmt.Println()
			tui.OK("Saved under /etc/duolink/certs/" + domain)
			tui.Info("fullchain: " + full)
			tui.Info("privkey:   " + key)
		}
		tui.PressEnter()
	case "2":
		fmt.Println()
		if err := acme.Run("list"); err != nil {
			tui.Error(err.Error())
		}
		tui.PressEnter()
	default:
		tui.Error("Invalid option.")
		tui.PressEnter()
	}
}

func createPairWizard(in *bufio.Reader) {
	tui.Clear()
	tui.Logo(Version)
	tui.Rule()
	fmt.Println()
	tui.Success("Create node pair")
	tui.Warn("Do this once on a trusted machine, then copy folders to both servers.")
	fmt.Println()
	if err := initpair.Run(initpair.Options{}, in); err != nil {
		tui.Error(err.Error())
	} else {
		fmt.Println()
		tui.OK("Done. Next → option 2 (Iran) and 3 (kharej).")
	}
	tui.PressEnter()
}

func setupIranScreen() {
	tui.Clear()
	tui.Logo(Version)
	tui.Rule()
	fmt.Println()
	tui.Success("Setup Iran (upload)")
	fmt.Println()
	tui.Info("1. Copy the upload/ folder from Create pair to this server")
	tui.Info("2. Issue TLS cert: menu → 7 TLS cert (XHTTP+TLS, not Reality)")
	tui.Info("3. Install with that certificate:")
	fmt.Println()
	fmt.Println(tui.Color(tui.Slate, "   sudo bash /usr/local/share/duolink/node-install.sh ./upload \\"))
	fmt.Println(tui.Color(tui.Slate, "     /etc/duolink/certs/UP_DOMAIN/fullchain.pem \\"))
	fmt.Println(tui.Color(tui.Slate, "     /etc/duolink/certs/UP_DOMAIN/privkey.pem"))
	fmt.Println()
	tui.Warn("Users connect to the Iran upload address for the uplink.")
	tui.Warn("After install: sudo duolink → Manage is mostly on kharej.")
	fmt.Println()
	tui.PressEnter()
}

func setupExitScreen() {
	tui.Clear()
	tui.Logo(Version)
	tui.Rule()
	fmt.Println()
	tui.Success("Setup kharej (abroad)")
	fmt.Println()
	tui.Info("1. Copy the kharej/ (exit/) folder from Create pair to this server")
	tui.Info("2. Issue TLS cert: menu → 7 TLS cert (XHTTP+TLS, not Reality)")
	tui.Info("3. Install with that certificate:")
	fmt.Println()
	fmt.Println(tui.Color(tui.Slate, "   sudo bash /usr/local/share/duolink/node-install.sh ./exit \\"))
	fmt.Println(tui.Color(tui.Slate, "     /etc/duolink/certs/DOWN_DOMAIN/fullchain.pem \\"))
	fmt.Println(tui.Color(tui.Slate, "     /etc/duolink/certs/DOWN_DOMAIN/privkey.pem"))
	fmt.Println()
	tui.Warn("Xray core is installed only on kharej.")
	tui.Warn("Then: sudo duolink → 4) Manage → get user link")
	fmt.Println()
	tui.PressEnter()
}

func manageMenu() {
	for {
		tui.Clear()
		tui.Logo(Version)
		tui.Rule()
		fmt.Println()
		tui.Success("Manage")
		tui.Warn("Run user actions on the kharej node.")
		fmt.Println()
		tui.MenuItem(1, "List users", "")
		tui.MenuItem(2, "Add user", "then restart duolink-core")
		tui.MenuItem(3, "Get link", "VLESS URI")
		tui.MenuItem(4, "Get JSON", "full client profile")
		tui.MenuItem(5, "Remove user", "then restart duolink-core")
		tui.MenuItem(0, "Back", "")
		fmt.Println()
		choice, ok := tui.PromptOrEnd("Select an option: ")
		if !ok || choice == "0" {
			return
		}
		switch choice {
		case "1":
			listUsers()
			tui.PressEnter()
		case "2":
			name := tui.Prompt("New user name: ")
			if err := addUser(name); err != nil {
				tui.Error(err.Error())
			}
			tui.PressEnter()
		case "3":
			name := tui.Prompt("User name: ")
			if err := getLink(name); err != nil {
				tui.Error(err.Error())
			}
			tui.PressEnter()
		case "4":
			name := tui.Prompt("User name: ")
			if err := getJSON(name); err != nil {
				tui.Error(err.Error())
			}
			tui.PressEnter()
		case "5":
			name := tui.Prompt("User name to remove: ")
			if err := removeUser(name); err != nil {
				tui.Error(err.Error())
			}
			tui.PressEnter()
		default:
			tui.Error("Invalid option.")
			tui.PressEnter()
		}
	}
}

func connectPanelWizard() {
	tui.Clear()
	tui.Logo(Version)
	tui.Rule()
	fmt.Println()
	tui.Success("Connect panel")
	tui.Warn("kharej: path → 127.0.0.1:PORT    Iran: same path → -")
	fmt.Println()
	path := tui.Prompt("Inbound path (e.g. /connect/shop): ")
	target := tui.Prompt("Target (kharej host:port or - on Iran): ")
	if err := PanelAdd(config.Dir(), path, target); err != nil {
		tui.Error(err.Error())
	}
	tui.PressEnter()
}

func showStatus() {
	if err := PrintStatus(os.Stdout); err != nil {
		tui.Error(err.Error())
	}
}

func PrintStatus(w io.Writer) error {
	dir := config.Dir()
	n, err := config.LoadNode(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", config.NodePath(dir), err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + n.Admin + "/status")
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			_, copyErr := io.Copy(w, resp.Body)
			return copyErr
		}
	}
	enc := json.NewEncoder(w)
	return enc.Encode(map[string]any{
		"role": n.Role, "active_streams": 0, "busy_rejections": 0,
		"upstream_errors": 0, "upload_body_bytes": 0, "download_body_bytes": 0,
	})
}

func showCapacity() {
	_ = PrintCapacity(os.Stdout)
}

func PrintCapacity(w io.Writer) error {
	cpus := 0
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		cpus = strings.Count(string(b), "processor\t")
		if cpus == 0 {
			cpus = strings.Count(string(b), "processor")
		}
	}
	mem := 0
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "MemTotal:") {
				fmt.Sscanf(line, "MemTotal: %d", &mem)
				mem /= 1024
				break
			}
		}
	}
	fd := 0
	if b, err := os.ReadFile("/proc/sys/fs/nr_open"); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(b)), "%d", &fd)
	}
	enc := json.NewEncoder(w)
	return enc.Encode(map[string]any{
		"CPUs": cpus, "MemoryMiB": mem, "FileLimit": fd,
		"Streams": 0, "Sockets": 0, "Pools": cpus,
	})
}

func listUsers() {
	list, err := users.List(config.Dir())
	if err != nil {
		tui.Error(err.Error())
		return
	}
	if len(list) == 0 {
		tui.Warn("(no users)")
		return
	}
	for _, u := range list {
		fmt.Println(u.Email)
	}
}

func addUser(name string) error {
	if err := users.Add(config.Dir(), name); err != nil {
		return err
	}
	tui.OK("User added.")
	tui.Warn("Apply: sudo systemctl restart duolink-core")
	return nil
}

func removeUser(name string) error {
	if err := users.Remove(config.Dir(), name); err != nil {
		return err
	}
	tui.OK("User removed.")
	tui.Warn("Apply: sudo systemctl restart duolink-core")
	return nil
}

func getLink(name string) error {
	dir := config.Dir()
	n, err := config.LoadNode(dir)
	if err != nil {
		return err
	}
	u, err := users.Find(dir, name)
	if err != nil {
		return err
	}
	fmt.Println(users.LinkURI(n, u.ID, u.Email))
	return nil
}

func getJSON(name string) error {
	dir := config.Dir()
	n, err := config.LoadNode(dir)
	if err != nil {
		return err
	}
	u, err := users.Find(dir, name)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(users.ClientJSON(n, u.ID))
}

func PanelAdd(dir, path, target string) error {
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("path must start with /")
	}
	n, err := config.LoadNode(dir)
	if err != nil {
		return err
	}
	if n.InboundRoutes == nil {
		n.InboundRoutes = map[string]string{}
	}
	if target == "-" {
		target = ""
	}
	n.InboundRoutes[path] = target
	if err := config.SaveNode(dir, n); err != nil {
		return err
	}
	tui.OK("Saved.")
	tui.Warn("Apply: sudo systemctl restart duolink")
	return nil
}
