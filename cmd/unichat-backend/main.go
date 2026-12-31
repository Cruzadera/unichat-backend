// Command unichat-backend runs the WhatsApp and Telegram bridges locally, with a Matrix client API for UniChat.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	zlog "github.com/rs/zerolog/log"
	"golang.org/x/term"
	"maunium.net/go/mautrix/bridgev2"

	"github.com/whyyor/tuimessenger/internal/bridges"
	"github.com/whyyor/tuimessenger/internal/login"
	"github.com/whyyor/tuimessenger/internal/server"
)

// ownerMXID is "you", the only user.
const ownerMXID = server.Owner

type flags struct {
	networks      []string
	dataDir       string
	listen        string
	allowRemote   bool
	login         string
	setPassword   bool
	passwordStdin bool
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "service":
			os.Exit(runService(os.Args[2:]))
		case "version", "-version", "--version":
			os.Exit(runVersion())
		}
	}
	networks := flag.String("network", "", "comma-separated networks to run (default: networks in config.yaml, else all that can run): "+strings.Join(bridges.Available(), ", "))
	var f flags
	flag.StringVar(&f.dataDir, "data", defaultDataDir(), "folder for databases, sessions, media and config.yaml")
	flag.StringVar(&f.listen, "listen", server.DefaultListen, "address the Matrix client API listens on (this computer only, unless -allow-remote)")
	flag.BoolVar(&f.allowRemote, "allow-remote", false, "let -listen use a network address: only on an already encrypted network, e.g. a Tailscale address (the API has no TLS)")
	flag.StringVar(&f.login, "login", "", "log in to this network (one of -network) before running")
	flag.BoolVar(&f.setPassword, "set-password", false, "change the password clients log in with")
	flag.BoolVar(&f.passwordStdin, "password-stdin", false, "set that password from the first line of standard input, then exit")
	debug := flag.Bool("debug", false, "show debug logs")
	flag.Parse()
	if err := checkArgs(flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(2)
	}

	log := newLogger(*debug)
	for _, name := range strings.Split(*networks, ",") {
		if name = strings.TrimSpace(name); name != "" {
			f.networks = append(f.networks, name)
		}
	}
	// ctx is cancelled when you press Ctrl+C, which tells everything to stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log, f); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal().Err(err).Msg("Stopped with an error")
	}
}

// checkArgs refuses anything left after the flags: it would be ignored, along with every flag after it.
func checkArgs(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("unknown command %q; run unichat-backend -h for the options", args[0])
	}
	return nil
}

func run(ctx context.Context, log zerolog.Logger, f flags) error {
	if f.passwordStdin {
		if isTerminal() {
			return errors.New("-password-stdin reads the password from a pipe; in a terminal use -set-password")
		}
		return passwordFrom(ctx, log, f, os.Stdin)
	}
	// Before anything starts, so a wrong -listen fails at once.
	if err := server.CheckListen(f.listen, f.allowRemote); err != nil {
		return err
	}
	a, err := server.Open(ctx, server.Options{Log: log, DataDir: f.dataDir, Networks: f.networks, Version: versionString()})
	if err != nil {
		return err
	}
	term := login.NewTerminal()
	if err = ensurePassword(ctx, a, term, f.setPassword); err != nil {
		a.Close()
		return err
	}
	if err = a.Start(ctx); err != nil {
		a.Stop()
		return err
	}
	defer a.Stop()

	if f.login != "" {
		br := a.Bridge(f.login)
		if br == nil {
			return fmt.Errorf("-login %s isn't one of the networks being run", f.login)
		}
		if err = addLogin(ctx, br, term); err != nil {
			return err
		}
	}
	return serve(ctx, log, a, f.listen)
}

// passwordFrom sets the password clients log in with from the first line of in, so a client can choose it with no
// terminal. No network is started.
func passwordFrom(ctx context.Context, log zerolog.Logger, f flags, in io.Reader) error {
	if f.setPassword || f.login != "" || f.allowRemote || (f.listen != "" && f.listen != server.DefaultListen) {
		return errors.New("-password-stdin only sets the password: use it without -set-password, -login, -listen and -allow-remote")
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("failed to read the password: %w", err)
	}
	a, err := server.Open(ctx, server.Options{Log: log, DataDir: f.dataDir, Networks: f.networks})
	if err != nil {
		return err
	}
	defer a.Close()
	if err = a.ReplacePassword(ctx, strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")); err != nil {
		return err
	}
	log.Info().Msg("Password set")
	return nil
}

// ensurePassword generates the client password the first time, or asks for one when -set-password is given.
func ensurePassword(ctx context.Context, a *server.Backend, term *login.Terminal, change bool) error {
	if !change {
		return a.EnsurePassword(ctx)
	}
	if !isTerminal() {
		return errors.New("-set-password asks for the password: run it in a terminal, or pipe it to -password-stdin")
	}
	fmt.Println("Choose the password clients will log in with (user \"" + ownerMXID.Localpart() + "\").")
	for {
		first, err := term.AskSecret("Password: ")
		if err != nil {
			return err
		}
		second, err := term.AskSecret("Again: ")
		if err != nil {
			return err
		}
		if first != second {
			fmt.Println("The two didn't match, try again.")
			continue
		}
		if err = a.ReplacePassword(ctx, first); err != nil {
			fmt.Println(err)
			continue
		}
		return nil
	}
}

func addLogin(ctx context.Context, br *bridgev2.Bridge, term *login.Terminal) error {
	user, err := br.GetUserByMXID(ctx, ownerMXID)
	if err != nil {
		return err
	}
	flowID, err := term.ChooseFlow(br.Network.GetLoginFlows())
	if err != nil {
		return err
	}
	proc, err := br.Network.CreateLogin(ctx, user, flowID)
	if err != nil {
		return fmt.Errorf("failed to start login: %w", err)
	}
	userLogin, err := term.Run(ctx, proc)
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	fmt.Printf("\nLogged in to %s as %q.\n", br.ID, userLogin.RemoteName)
	return nil
}

// serve runs the client API until Ctrl+C.
func serve(ctx context.Context, log zerolog.Logger, a *server.Backend, addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	password := "your password (-set-password sets a new one)"
	if _, err = os.Stat(a.PasswordPath()); err == nil {
		password = "the password in " + a.PasswordPath()
	}
	log.Info().Msgf("Ready. Log in to http://%s as %s with %s. Press Ctrl+C to stop.", listener.Addr(), ownerMXID.Localpart(), password)
	return a.Serve(ctx, listener)
}

func defaultDataDir() string { return server.DefaultDataDir() }

func isTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func newLogger(debug bool) zerolog.Logger {
	level := zerolog.InfoLevel
	if debug {
		level = zerolog.DebugLevel
	}
	// No colour codes when the output goes to a file (the service's log), only in a terminal.
	noColor := !term.IsTerminal(int(os.Stderr.Fd()))
	logger := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.TimeOnly, NoColor: noColor}).
		Level(level).With().Timestamp().Logger()
	zlog.Logger = logger // some libraries log through zerolog's global logger
	return logger
}
