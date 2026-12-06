package initpair

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/duolink/duolink/internal/certs"
	"github.com/duolink/duolink/internal/config"
	"github.com/duolink/duolink/internal/users"
)

type Options struct {
	Upload             string
	Download           string
	DownloadName       string
	Backhaul           string
	Out                string
	UploadFrontCIDRs   string
	DownloadFrontCIDRs string
}

func Run(opt Options, in *bufio.Reader) error {
	var err error
	if opt.Upload == "" {
		opt.Upload, err = ask(in, "1/5  Iran upload host:port   (e.g. up.example.org:443)", "")
		if err != nil {
			return err
		}
	}
	if opt.Download == "" {
		opt.Download, err = ask(in, "2/5  kharej download host:port (e.g. down.example.org:443)", "")
		if err != nil {
			return err
		}
	}
	if opt.DownloadName == "" {
		host, _, _ := net.SplitHostPort(opt.Download)
		if host == "" {
			host = opt.Download
		}
		opt.DownloadName, err = ask(in, "3/5  Download TLS name / SNI (Enter = download host)", host)
		if err != nil {
			return err
		}
		if opt.DownloadName == "" {
			opt.DownloadName = host
		}
	}
	if opt.Backhaul == "" {
		opt.Backhaul, err = ask(in, "4/5  Private link host:port  (e.g. link.example.org:9443)", "")
		if err != nil {
			return err
		}
	}
	if opt.Out == "" {
		opt.Out, err = ask(in, "5/5  Output folder", "duolink-pair")
		if err != nil {
			return err
		}
		if opt.Out == "" {
			opt.Out = "duolink-pair"
		}
	}

	for _, hp := range []struct{ label, v string }{
		{"upload", opt.Upload},
		{"download", opt.Download},
		{"backhaul", opt.Backhaul},
	} {
		if _, _, err := net.SplitHostPort(hp.v); err != nil {
			return fmt.Errorf("%s must be host:port: %s", hp.label, hp.v)
		}
	}

	pathID, err := users.NewPathID()
	if err != nil {
		return err
	}
	path := "/connect/" + pathID

	_, backPort, err := net.SplitHostPort(opt.Backhaul)
	if err != nil {
		return err
	}

	ca, err := certs.NewLinkCA()
	if err != nil {
		return err
	}
	caPEM := ca.CAPEM()
	upCert, upKey, err := ca.Issue("duolink-upload.internal", 2)
	if err != nil {
		return err
	}
	exCert, exKey, err := ca.Issue("duolink-exit.internal", 2)
	if err != nil {
		return err
	}

	uploadFront := splitCIDRs(opt.UploadFrontCIDRs)
	downloadFront := splitCIDRs(opt.DownloadFrontCIDRs)

	base := opt.Out
	uploadDir := filepath.Join(base, "upload")
	exitDir := filepath.Join(base, "exit")

	uploadNode := &config.Node{
		Role:            "upload",
		Upload:          opt.Upload,
		Download:        opt.Download,
		DownloadTLSName: opt.DownloadName,
		Backhaul:        opt.Backhaul,
		PublicListen:    ":443",
		BackListen:      "",
		Core:            "127.0.0.1:19081",
		Admin:           "127.0.0.1:19080",
		Path:            path,
		MaxStreams:      0,
		FrontNetworks:   uploadFront,
	}
	exitNode := &config.Node{
		Role:            "exit",
		Upload:          opt.Upload,
		Download:        opt.Download,
		DownloadTLSName: opt.DownloadName,
		Backhaul:        opt.Backhaul,
		PublicListen:    ":443",
		BackListen:      ":" + backPort,
		Core:            "127.0.0.1:19081",
		Admin:           "127.0.0.1:19080",
		Path:            path,
		MaxStreams:      0,
		FrontNetworks:   downloadFront,
	}

	core, err := config.DefaultCore(path, exitNode.Core)
	if err != nil {
		return err
	}
	uid, err := users.NewUUID()
	if err != nil {
		return err
	}
	config.FirstUserSeed(core, "first-user", uid)

	if err := os.MkdirAll(base, 0o700); err != nil {
		return err
	}
	if err := certs.WritePair(uploadDir, "upload", caPEM, upCert, upKey); err != nil {
		return err
	}
	if err := certs.WritePair(exitDir, "exit", caPEM, exCert, exKey); err != nil {
		return err
	}
	if err := config.SaveNode(uploadDir, uploadNode); err != nil {
		return err
	}
	if err := config.SaveNode(exitDir, exitNode); err != nil {
		return err
	}
	if err := config.SaveCore(exitDir, core); err != nil {
		return err
	}

	abs, _ := filepath.Abs(base)
	fmt.Printf("Created %s — copy upload/ (Iran) and exit/ (kharej) to their servers.\n", abs)
	return nil
}

func ask(in *bufio.Reader, prompt, def string) (string, error) {
	if def != "" {
		fmt.Printf("%s [%s]: ", prompt, def)
	} else {
		fmt.Printf("%s > ", prompt)
	}
	line, err := in.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	return line, nil
}

func splitCIDRs(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
