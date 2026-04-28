package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

func main() {
	var (
		port      int
		listenIP  string
		enableLog bool
		maxConns  int
		filter    string
		noQR      bool
	)

	flag.IntVar(&port, "port", 8000, "server port")
	flag.IntVar(&port, "p", 8000, "server port (shorthand)")
	flag.StringVar(&listenIP, "ip", "", "IP address to use in QR code / URL (auto-detect if empty)")
	flag.StringVar(&listenIP, "i", "", "IP address (shorthand)")
	flag.BoolVar(&enableLog, "log", false, "enable access logging to server.log")
	flag.BoolVar(&enableLog, "l", false, "enable access logging (shorthand)")
	flag.IntVar(&maxConns, "max-conn", 0, "max concurrent connections (0 = unlimited)")
	flag.IntVar(&maxConns, "m", 0, "max concurrent connections (shorthand)")
	flag.StringVar(&filter, "filter", "", "allowed file extensions, comma-separated (e.g. '.pdf,.txt')")
	flag.StringVar(&filter, "f", "", "allowed file extensions (shorthand)")
	flag.BoolVar(&noQR, "no-qr", false, "disable QR code output")
	flag.Parse()

	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting current directory: %v\n", err)
		os.Exit(1)
	}

	filterExts := parseFilter(filter)

	h := &fileHandler{
		root:       root,
		filterExts: filterExts,
		sem:        makeSem(maxConns),
	}

	if enableLog {
		f, err := os.Create(filepath.Join(root, "server.log"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating log file: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		h.logger = log.New(f, "", log.LstdFlags)
	}

	fs := http.FileServer(http.Dir(root))
	h.handler = fs

	http.Handle("/", h)

	if listenIP == "" {
		listenIP = detectLANIP()
	}
	url := fmt.Sprintf("http://%s:%d", listenIP, port)

	fmt.Println("=== LAN File Sharing Server ===")
	fmt.Printf("  Directory: %s\n", root)
	fmt.Printf("  Listening: %s\n", url)
	if len(filterExts) > 0 {
		exts := make([]string, 0, len(filterExts))
		for ext := range filterExts {
			exts = append(exts, ext)
		}
		fmt.Printf("  Filter:    %s\n", strings.Join(exts, ", "))
	}
	if maxConns > 0 {
		fmt.Printf("  Max conns: %d\n", maxConns)
	}
	if enableLog {
		fmt.Println("  Logging:   server.log")
	}
	fmt.Println()

	if !noQR {
		qr, err := qrcode.New(url, qrcode.Medium)
		if err != nil {
			fmt.Fprintf(os.Stderr, "QR generation failed: %v\n", err)
		} else {
			fmt.Println(qr.ToString(false))
			fmt.Println("Scan the QR code above to access the server")
		}
	}

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("\nPress Ctrl+C to stop.\n")
	if err := http.ListenAndServe(addr, nil); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}

func parseFilter(s string) map[string]bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	m := make(map[string]bool, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			if !strings.HasPrefix(p, ".") {
				p = "." + p
			}
			m[strings.ToLower(p)] = true
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func makeSem(n int) chan struct{} {
	if n <= 0 {
		return nil
	}
	return make(chan struct{}, n)
}

func detectLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}

	type candidate struct {
		ip    string
		score int // higher = better
	}

	var candidates []candidate

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		ip := interfaceIPv4(iface)
		if ip == "" {
			continue
		}

		name := strings.ToLower(iface.Name)
		score := 0

		// Top priority: Wi-Fi / WLAN
		if strings.Contains(name, "wi-fi") || strings.Contains(name, "wlan") || strings.Contains(name, "无线") {
			score = 100
		} else if strings.Contains(name, "eth") || strings.Contains(name, "以太网") || strings.Contains(name, "local area") {
			score = 80
		}

		// Penalize virtual / tunnel interfaces
		virt := []string{"virtual", "vmware", "vbox", "docker", "vpn", "hyper-v", "tunnel", "teredo", "isatap", "vethernet", "loopback", "pseudo", "bluetooth", "usb"}
		for _, v := range virt {
			if strings.Contains(name, v) {
				score -= 50
				break
			}
		}

		candidates = append(candidates, candidate{ip: ip, score: score})
	}

	if len(candidates) == 0 {
		return "127.0.0.1"
	}

	// If there are multiple good candidates, show them all
	if len(candidates) > 1 {
		ips := make([]string, len(candidates))
		for i, c := range candidates {
			ips[i] = c.ip
		}
		fmt.Printf("  Detected IPs: %s\n", strings.Join(ips, ", "))
	}

	// Pick the highest-scored one
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.score > best.score {
			best = c
		}
	}
	return best.ip
}

func interfaceIPv4(iface net.Interface) string {
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
			return ipNet.IP.String()
		}
	}
	return ""
}

type fileHandler struct {
	root       string
	filterExts map[string]bool
	logger     *log.Logger
	sem        chan struct{}
	handler    http.Handler
}

func (h *fileHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.sem != nil {
		select {
		case h.sem <- struct{}{}:
			defer func() { <-h.sem }()
		default:
			http.Error(w, "Server is busy, please try again later.", http.StatusServiceUnavailable)
			return
		}
	}

	if h.logger != nil {
		h.logger.Printf("%s %s %s %s", r.RemoteAddr, r.Method, r.URL.Path, r.UserAgent())
	}

	ext := strings.ToLower(filepath.Ext(r.URL.Path))
	if len(h.filterExts) > 0 && ext != "" && !h.filterExts[ext] {
		http.Error(w, "File type not allowed", http.StatusForbidden)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	h.handler.ServeHTTP(w, r)
	// Suppress http.FileServer's automatic error log on 404
	io.Copy(io.Discard, r.Body)
}
