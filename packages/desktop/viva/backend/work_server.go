package backend

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// 独立服务只暴露工作台。桌面归档、配对、全库MCP和设备管理不挂载到这个监听器。
func ServeProject(dir, project string, args []string, output io.Writer) error {
	flags := flag.NewFlagSet("memodock-web", flag.ContinueOnError)
	flags.SetOutput(output)
	addr := flags.String("listen", "127.0.0.1:43280", "listen address")
	host := flags.String("host", "", "public hostname including port for TLS")
	cert := flags.String("cert", "", "TLS certificate path")
	key := flags.String("key", "", "TLS private key path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected argument")
	}
	if project == "." {
		var err error
		project, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	if !contextProject(project) {
		return errContextProject
	}
	ip, _, err := net.SplitHostPort(*addr)
	if err != nil {
		return err
	}
	secure := *cert != "" || *key != ""
	if secure {
		if *cert == "" || *key == "" || *host == "" || strings.ContainsAny(*host, "/#?@\\ \n\r") {
			return errors.New("请指定TLS证书、私钥和对外主机名")
		}
	} else if !net.ParseIP(ip).IsLoopback() || *host != "" {
		return errors.New("对外访问必须使用TLS和明确的主机名")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := OpenStore(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	s := newService(ctx, db, "")
	token, err := s.owner(project, 30*24*time.Hour)
	if err != nil {
		return err
	}
	secret, err := os.CreateTemp(dir, ".workspace-owner-")
	if err != nil {
		return err
	}
	defer os.Remove(secret.Name())
	_, err = io.WriteString(secret, token+"\n")
	if err = errors.Join(err, secret.Close()); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	scheme, authority := "http", ln.Addr().String()
	if secure {
		scheme, authority = "https", *host
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handlers.RLock()
		defer s.handlers.RUnlock()
		if !strings.EqualFold(r.Host, authority) || ctx.Err() != nil {
			http.Error(w, "Forbidden host", 403)
			return
		}
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/work/", http.StatusTemporaryRedirect)
			return
		}
		s.serveWork(w, r, project)
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 65 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	defer func() {
		cancel()
		server.Close()
		s.handlers.Lock()
		s.handlers.Unlock()
		s.work.jobs.Wait()
	}()
	done := make(chan struct{})
	go func() { defer close(done); s.workSchedule(project) }()
	defer func() { cancel(); <-done }()
	go func() { <-ctx.Done(); server.Close() }()
	fmt.Fprintf(output, "MemoDock %s://%s/work/\nOwner credential file: %s\n", scheme, authority, filepath.Clean(secret.Name()))
	if secure {
		err = server.ServeTLS(ln, *cert, *key)
	} else {
		err = server.Serve(ln)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
