package cli

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/duolink/duolink/internal/acme"
	"github.com/duolink/duolink/internal/config"
	"github.com/duolink/duolink/internal/initpair"
	"github.com/duolink/duolink/internal/menu"
	"github.com/duolink/duolink/internal/serve"
	"github.com/duolink/duolink/internal/users"
)

func Main(args []string) int {
	in := bufio.NewReader(os.Stdin)
	if len(args) == 0 {
		if err := menu.Run(in); err != nil {
			fmt.Fprintln(os.Stderr, "Duolink:", err)
			return 1
		}
		return 0
	}

	cmd := args[0]
	rest := args[1:]
	var err error
	switch cmd {
	case "help", "-h", "--help":
		printHelp()
	case "version", "-v", "--version":
		fmt.Println(menu.Version)
	case "menu":
		err = menu.Run(in)
	case "init":
		err = runInit(rest, in)
	case "status":
		err = menu.PrintStatus(os.Stdout)
	case "capacity":
		err = menu.PrintCapacity(os.Stdout)
	case "cert":
		err = runCert(rest)
	case "serve":
		err = serve.Run()
	case "user":
		err = runUser(rest)
	case "panel":
		err = runPanel(rest)
	case "front-config":
		err = runFrontConfig(rest)
	case "fixture":
		err = runFixture(rest)
	case "bench":
		err = runBench(rest)
	default:
		fmt.Fprintln(os.Stderr, "Duolink: unknown command:", cmd)
		printHelp()
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Duolink:", err)
		return 1
	}
	return 0
}

func printHelp() {
	fmt.Println("Duolink " + menu.Version)
	fmt.Println("  XHTTP + TLS only (not Reality). Use cert for Let's Encrypt via acme.sh.")
	fmt.Println("  init [--upload host:port --download host:port --download-name name --backhaul host:port --out DIR]")
	fmt.Println("  menu | capacity | status | serve")
	fmt.Println("  cert issue DOMAIN [--email E] [--webroot DIR] | cert list | cert path DOMAIN")
	fmt.Println("  panel add /connect/NAME TARGET (use - on upload)")
	fmt.Println("  user list | user add NAME | user remove NAME | user link NAME | user json NAME")
	fmt.Println("  fixture [-listen addr] | bench -target https://host/sample [-parallel 4 -mib 16]")
	fmt.Println("  DUOLINK_DIR selects node folder (default /etc/duolink).")
}

func runInit(args []string, in *bufio.Reader) error {
	fs := newFlagSet("init")
	upload := fs.String("upload", "", "upload host:port")
	download := fs.String("download", "", "download host:port")
	downloadName := fs.String("download-name", "", "name or IP on exit TLS certificate")
	backhaul := fs.String("backhaul", "", "private link host:port")
	out := fs.String("out", "", "new folder")
	upFront := fs.String("upload-front-cidrs", "", "trusted upload proxy networks, comma separated")
	downFront := fs.String("download-front-cidrs", "", "trusted download proxy networks, comma separated")
	if err := fs.Parse(args); err != nil {
		return err
	}
	opt := initpair.Options{
		Upload:             *upload,
		Download:           *download,
		DownloadName:       *downloadName,
		Backhaul:           *backhaul,
		Out:                *out,
		UploadFrontCIDRs:   *upFront,
		DownloadFrontCIDRs: *downFront,
	}
	if opt.Out == "" && opt.Upload != "" && opt.Download != "" && opt.Backhaul != "" {
		opt.Out = "duolink-pair"
	}
	return initpair.Run(opt, in)
}

func runUser(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("user list | add | remove | link | json")
	}
	dir := config.Dir()
	switch args[0] {
	case "list":
		list, err := users.List(dir)
		if err != nil {
			return err
		}
		for _, u := range list {
			fmt.Println(u.Email)
		}
		return nil
	case "add":
		if len(args) < 2 {
			return fmt.Errorf("user add NAME")
		}
		return users.Add(dir, args[1])
	case "remove":
		if len(args) < 2 {
			return fmt.Errorf("user remove NAME")
		}
		return users.Remove(dir, args[1])
	case "link":
		if len(args) < 2 {
			return fmt.Errorf("user link NAME")
		}
		n, err := config.LoadNode(dir)
		if err != nil {
			return err
		}
		u, err := users.Find(dir, args[1])
		if err != nil {
			return err
		}
		fmt.Println(users.LinkURI(n, u.ID, u.Email))
		return nil
	case "json":
		if len(args) < 2 {
			return fmt.Errorf("user json NAME")
		}
		n, err := config.LoadNode(dir)
		if err != nil {
			return err
		}
		u, err := users.Find(dir, args[1])
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(users.ClientJSON(n, u.ID))
	default:
		return fmt.Errorf("unknown user subcommand")
	}
}

func runCert(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("cert issue DOMAIN | cert list | cert path DOMAIN")
	}
	return acme.Run(args...)
}

func runPanel(args []string) error {
	if len(args) < 3 || args[0] != "add" {
		return fmt.Errorf("panel add /connect/NAME TARGET")
	}
	return menu.PanelAdd(config.Dir(), args[1], args[2])
}

func runFrontConfig(args []string) error {
	fs := newFlagSet("front-config")
	listen := fs.String("listen", "0.0.0.0:443", "local edge IP:port")
	origin := fs.String("origin", "", "private origin IP:port")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *origin == "" {
		return fmt.Errorf("-origin is required")
	}
	fmt.Printf(`global
    user haproxy
    group haproxy

defaults
    mode tcp
    timeout connect 10s
    timeout client 15m
    timeout server 15m

frontend duolink_public
    bind %s
    default_backend duolink_origin

backend duolink_origin
    server node %s
`, *listen, *origin)
	return nil
}

func runFixture(args []string) error {
	fs := newFlagSet("fixture")
	listen := fs.String("listen", "127.0.0.1:19090", "bind address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	token := os.Getenv("DUOLINK_BENCH_TOKEN")
	if token == "" {
		return fmt.Errorf("set DUOLINK_BENCH_TOKEN")
	}
	mux := httpishFixture(token)
	fmt.Println("fixture listening on", *listen)
	return serveHTTP(*listen, mux)
}

func runBench(args []string) error {
	fs := newFlagSet("bench")
	socks := fs.String("socks", "127.0.0.1:10808", "client SOCKS5 address")
	target := fs.String("target", "", "URL of your /sample fixture")
	parallel := fs.Int("parallel", 4, "simultaneous workers")
	mib := fs.Int("mib", 16, "MiB per worker, per direction")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *target == "" {
		return fmt.Errorf("-target is required")
	}
	return runBenchFull(*socks, *target, *parallel, *mib)
}

// silence unused flag import when only newFlagSet wrappers are used from this file
var _ = flag.ErrHelp
