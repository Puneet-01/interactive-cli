package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/chzyer/readline"
	"github.com/puneet/cli-auth/internal/auth"
	"github.com/puneet/cli-auth/internal/models"
	"golang.org/x/term"
)

// App is the interactive CLI application.
type App struct {
	auth        *auth.Service
	reader      *bufio.Reader
	sessionID   string
	user        *models.User
	session     *models.Session
	pendingTOTP *models.User
}

// NewApp creates a new CLI application.
func NewApp(authService *auth.Service) *App {
	return &App{
		auth:   authService,
		reader: bufio.NewReader(os.Stdin),
	}
}

// Run starts the interactive CLI loop.
func (a *App) Run(ctx context.Context) {
	fmt.Println("Welcome to CLI Auth System")
	fmt.Println("Type 'help' for available commands.")

	for {
		if err := ctx.Err(); err != nil {
			return
		}

		input := a.readLine()
		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		parts := strings.Fields(input)
		cmd := strings.ToLower(parts[0])

		if !a.handleCommand(ctx, cmd, parts) {
			return
		}
	}
}

func (a *App) promptPrefix() string {
	if a.isLoggedIn() {
		return fmt.Sprintf("%s> ", a.user.Username)
	}
	return "auth> "
}

func (a *App) readLine() string {
	prefix := a.promptPrefix()

	if useInteractiveInput() {
		if line, ok := a.readLineInteractive(prefix); ok {
			return line
		}
	}

	return a.readLineSimple(prefix)
}

func useInteractiveInput() bool {
	if os.Getenv("SIMPLE_CLI") != "" {
		return false
	}
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func (a *App) readLineInteractive(prefix string) (string, bool) {
	items := make([]readline.PrefixCompleterInterface, 0, len(a.availableCommands()))
	for _, cmd := range a.availableCommands() {
		items = append(items, readline.PcItem(cmd))
	}

	rl, err := readline.NewEx(&readline.Config{
		Prompt:          prefix,
		AutoComplete:    readline.NewPrefixCompleter(items...),
		HistoryFile:     filepath.Join(os.TempDir(), "cli-auth-history"),
		HistoryLimit:    200,
		InterruptPrompt: "^C",
	})
	if err != nil {
		return "", false
	}
	defer rl.Close()

	line, err := rl.Readline()
	if err == readline.ErrInterrupt {
		fmt.Println()
		return "", true
	}
	if err == io.EOF {
		return "exit", true
	}
	if err != nil {
		a.printError(fmt.Errorf("reading input: %w", err))
		return "", true
	}

	return strings.TrimSpace(line), true
}

func (a *App) readLineSimple(prefix string) string {
	fmt.Print(prefix)
	line, err := a.reader.ReadString('\n')
	if err != nil {
		if err != io.EOF {
			a.printError(fmt.Errorf("reading input: %w", err))
		}
		return ""
	}
	return strings.TrimSpace(line)
}

func (a *App) availableCommands() []string {
	if a.isLoggedIn() {
		return []string{"whoami", "enable-2fa", "disable-2fa", "logout", "help", "clear", "exit"}
	}
	return []string{"register", "login", "help", "clear", "exit"}
}

func (a *App) handleCommand(ctx context.Context, cmd string, parts []string) bool {
	switch cmd {
	case "help":
		a.showHelp()
	case "clear":
		a.cmdClear()
	case "exit":
		fmt.Println("Goodbye!")
		return false
	case "register":
		a.cmdRegister(ctx)
	case "login":
		a.cmdLogin(ctx)
	case "whoami":
		a.cmdWhoami(ctx)
	case "enable-2fa":
		a.cmdEnable2FA(ctx)
	case "disable-2fa":
		a.cmdDisable2FA(ctx)
	case "logout":
		a.cmdLogout(ctx)
	default:
		fmt.Printf("Error: unknown command '%s'. Type 'help' for available commands.\n", cmd)
	}
	return true
}

func (a *App) cmdClear() {
	fmt.Print("\033[H\033[2J")
}

func (a *App) showHelp() {
	fmt.Println("\nAvailable commands:")
	if a.isLoggedIn() {
		fmt.Println("  whoami       - Show current user details")
		fmt.Println("  enable-2fa   - Enable TOTP-based two-factor authentication")
		fmt.Println("  disable-2fa  - Disable two-factor authentication")
		fmt.Println("  logout       - End the current session")
		fmt.Println("  help         - Show this help message")
		fmt.Println("  clear        - Clear the terminal screen")
		fmt.Println("  exit         - Quit the program")
	} else {
		fmt.Println("  register     - Create a new user account")
		fmt.Println("  login        - Log in with username and password")
		fmt.Println("  help         - Show this help message")
		fmt.Println("  clear        - Clear the terminal screen")
		fmt.Println("  exit         - Quit the program")
	}
	fmt.Println()
}

func (a *App) printError(err error) {
	if err == nil {
		return
	}
	fmt.Printf("Error: %s\n", userFacingError(err))
}

func (a *App) printSuccess(msg string) {
	fmt.Printf("Success: %s\n", msg)
}

func userFacingError(err error) string {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return "invalid username or password"
	case errors.Is(err, auth.ErrInvalidTOTP):
		return "invalid TOTP code"
	case errors.Is(err, auth.ErrUserExists):
		return "username already exists — pick a different username"
	case errors.Is(err, auth.ErrSessionExpired):
		return "session has expired — please log in again"
	case errors.Is(err, auth.ErrTOTPAlreadyEnabled):
		return "two-factor authentication is already enabled"
	case errors.Is(err, auth.ErrTOTPNotEnabled):
		return "two-factor authentication is not enabled"
	case errors.Is(err, auth.ErrAccountLocked):
		return err.Error()
	default:
		msg := err.Error()
		if strings.Contains(msg, "password must be") || strings.Contains(msg, "username must be") || strings.Contains(msg, "username may only") {
			return msg
		}
		return msg
	}
}

func (a *App) cmdRegister(ctx context.Context) {
	if a.isLoggedIn() {
		a.printError(errors.New("you are already logged in — log out first"))
		return
	}

	username := a.prompt("Username: ")
	password := a.promptPassword("Password: ")
	confirm := a.promptPassword("Confirm password: ")

	if password != confirm {
		a.printError(errors.New("passwords do not match"))
		return
	}

	user, err := a.auth.Register(ctx, username, password)
	if err != nil {
		a.printError(err)
		return
	}

	a.printSuccess(fmt.Sprintf("account '%s' created — you can now log in", user.Username))
}

func (a *App) cmdLogin(ctx context.Context) {
	if a.isLoggedIn() {
		a.printError(errors.New("you are already logged in — log out first"))
		return
	}

	username := a.prompt("Username: ")

	for {
		password := a.promptPassword("Password: ")

		result, err := a.auth.Login(ctx, username, password)
		if err != nil {
			if errors.Is(err, auth.ErrInvalidCredentials) {
				if result != nil && result.RemainingAttempts > 0 {
					fmt.Printf("Error: invalid username or password — %d attempt(s) remaining before lockout.\n", result.RemainingAttempts)
					continue
				}
				a.printError(err)
				return
			}
			a.printError(err)
			return
		}

		if result.NeedsTOTP {
			a.pendingTOTP = result.User
			code := a.prompt("TOTP code: ")
			session, err := a.auth.VerifyTOTP(ctx, result.User, code)
			if err != nil {
				a.pendingTOTP = nil
				a.printError(err)
				return
			}
			a.setSession(session, result.User)
		} else {
			a.setSession(result.Session, result.User)
		}

		a.displayUserDetails()
		return
	}
}

func (a *App) cmdWhoami(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	user, session, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err != nil {
		a.clearSession()
		a.printError(err)
		return
	}

	a.user = user
	a.session = session
	a.displayUserDetails()
}

func (a *App) cmdEnable2FA(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	user, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err != nil {
		a.clearSession()
		a.printError(err)
		return
	}

	if user.TOTPEnabled {
		a.printError(errors.New("two-factor authentication is already enabled"))
		return
	}

	setup, err := a.auth.PrepareEnableTOTP(user.Username)
	if err != nil {
		a.printError(err)
		return
	}

	fmt.Println("\nScan this secret into Google Authenticator (or compatible app):")
	fmt.Printf("  Secret: %s\n", setup.Secret)
	fmt.Printf("  URI:    %s\n", setup.URI)
	fmt.Println("\nEnter the 6-digit code from your authenticator to confirm:")

	code := a.prompt("TOTP code: ")
	if err := a.auth.ConfirmEnableTOTP(ctx, user.ID, setup.Secret, code); err != nil {
		a.printError(err)
		return
	}

	refreshed, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err == nil {
		a.user = refreshed
	}

	a.printSuccess("two-factor authentication enabled")
}

func (a *App) cmdDisable2FA(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	user, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err != nil {
		a.clearSession()
		a.printError(err)
		return
	}

	if !user.TOTPEnabled {
		a.printError(errors.New("two-factor authentication is not enabled"))
		return
	}

	password := a.promptPassword("Enter your password to confirm: ")
	if err := a.auth.DisableTOTP(ctx, user.ID, password); err != nil {
		a.printError(err)
		return
	}

	refreshed, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err == nil {
		a.user = refreshed
	}

	a.printSuccess("two-factor authentication disabled")
}

func (a *App) cmdLogout(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	if err := a.auth.Logout(ctx, a.sessionID); err != nil {
		a.printError(err)
		return
	}

	a.clearSession()
	a.printSuccess("logged out")
}

func (a *App) displayUserDetails() {
	mfaStatus := "disabled"
	if a.user.TOTPEnabled {
		mfaStatus = "enabled"
	}

	lastLogin := "never"
	if a.user.LastLoginAt != nil {
		lastLogin = a.user.LastLoginAt.Format(time.RFC3339)
	}

	fmt.Println("\n--- User Details ---")
	fmt.Printf("  Username:            %s\n", a.user.Username)
	fmt.Printf("  Registration date:   %s\n", a.user.CreatedAt.Format(time.RFC3339))
	fmt.Printf("  MFA status:          %s\n", mfaStatus)
	fmt.Printf("  Session expires:     %s\n", a.session.ExpiresAt.Format(time.RFC3339))
	fmt.Printf("  Last login:          %s\n", lastLogin)
	fmt.Println("--------------------")
}

func (a *App) isLoggedIn() bool {
	return a.sessionID != "" && a.user != nil
}

func (a *App) requireLogin() bool {
	if !a.isLoggedIn() {
		a.printError(errors.New("you must be logged in — use 'login' first"))
		return false
	}
	return true
}

func (a *App) setSession(session *models.Session, user *models.User) {
	a.sessionID = session.ID
	a.session = session
	a.user = user
	a.pendingTOTP = nil
}

func (a *App) clearSession() {
	a.sessionID = ""
	a.session = nil
	a.user = nil
	a.pendingTOTP = nil
}

func (a *App) prompt(label string) string {
	fmt.Print(label)
	line, err := a.reader.ReadString('\n')
	if err != nil {
		if err != io.EOF {
			a.printError(fmt.Errorf("reading input: %w", err))
		}
		return ""
	}
	return strings.TrimSpace(line)
}

func (a *App) promptPassword(label string) string {
	fmt.Print(label)
	bytePassword, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println()
	if err != nil {
		a.printError(fmt.Errorf("reading password: %w", err))
		return ""
	}
	return strings.TrimSpace(string(bytePassword))
}
