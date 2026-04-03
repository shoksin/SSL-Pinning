package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"ssl-pinning-lab/internal/marketdata"
)

func main() {
	addr := flag.String("addr", ":8443", "HTTPS listen address")
	certChoice := flag.String("cert", "a", "пара из каталога certs/: a (как у клиента) или b (другой сертификат — pinning отклонит); игнорируется, если заданы -tls-cert и -tls-key")
	tlsCert := flag.String("tls-cert", "", "полный путь к PEM сертификата (вместе с -tls-key заменяет -cert)")
	tlsKey := flag.String("tls-key", "", "полный путь к PEM приватного ключа")
	flag.Parse()

	certPath, keyPath, err := resolveCertPaths(*certChoice, *tlsCert, *tlsKey)
	if err != nil {
		log.Fatal(err)
	}

	var mu sync.Mutex
	var cached *marketdata.Payload
	var cachedAt time.Time

	refresh := func(ctx context.Context) (*marketdata.Payload, error) {
		hc := &http.Client{Timeout: 15 * time.Second}
		return marketdata.Fetch(ctx, hc)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/stocks-data.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		mu.Lock()
		if cached != nil && time.Since(cachedAt) < 5*time.Minute {
			p := cached
			mu.Unlock()
			writeJSON(w, p)
			return
		}
		mu.Unlock()

		p, err := refresh(ctx)
		if err != nil {
			log.Printf("fetch upstream: %v", err)
			http.Error(w, "не удалось получить данные с внешнего API", http.StatusBadGateway)
			return
		}
		mu.Lock()
		cached, cachedAt = p, time.Now()
		mu.Unlock()
		writeJSON(w, p)
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, "SSL Pinning Lab — GET /stocks-data.json\n")
	})

	srv := &http.Server{
		Addr:    *addr,
		Handler: mux,
	}

	go func() {
		log.Printf("HTTPS %s (TLS: %s + %s)", *addr, certPath, keyPath)
		if err := srv.ListenAndServeTLS(certPath, keyPath); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func resolveCertPaths(choice, tlsCertPath, tlsKeyPath string) (certPEM, keyPEM string, err error) {
	if tlsCertPath != "" || tlsKeyPath != "" {
		if tlsCertPath == "" || tlsKeyPath == "" {
			return "", "", fmt.Errorf("для своих файлов укажите оба флага: -tls-cert и -tls-key")
		}
		return tlsCertPath, tlsKeyPath, nil
	}
	return pathsForCert(choice)
}

func pathsForCert(choice string) (certPEM, keyPEM string, err error) {
	root, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	switch strings.ToLower(strings.TrimSpace(choice)) {
	case "a":
		return root + "/certs/server-a.pem", root + "/certs/server-a.key", nil
	case "b":
		return root + "/certs/server-b.pem", root + "/certs/server-b.key", nil
	default:
		return "", "", fmt.Errorf("-cert: ожидается a или b, получено %q", choice)
	}
}

func writeJSON(w http.ResponseWriter, p *marketdata.Payload) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(p); err != nil {
		log.Printf("encode json: %v", err)
	}
}
