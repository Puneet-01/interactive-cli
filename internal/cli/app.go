package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/c-bata/go-prompt"
	"github.com/puneet/cli-auth/internal/auth"
	"github.com/puneet/cli-auth/internal/models"
	"golang.org/x/term"
)

// App is the interactive CLI application.
type App struct {
	auth       *auth.Service
	reader     *bufio.Reader
	sessionID  string
	user       *models.User
	session    *models.Session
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

func (a *App) readLine() string {
	prefix := "auth> "
	if a.isLoggedIn() {
		prefix = fmt.Sprintf("%s> ", a.user.Username)
	}

	if useAdvancedPrompt() {
		executor := func(in prompt.Document) []prompt.Suggest {
			return a.commandSuggestions(in)
		}
		return prompt.Input(prefix, executor,
			prompt.OptionTitle("CLI Auth"),
			prompt.OptionPrefixTextColor(prompt.Yellow),
		)
	}

	fmt.Print(prefix)
	line, err := a.reader.ReadString('\n')
	if err != nil {
		if err != io.EOF {
			fmt.Printf("Error reading input: %v\n", err)
		}
		return ""
	}
	return strings.TrimSpace(line)
}

// useAdvancedPrompt enables go-prompt tab completion on local terminals only.
// Docker and other non-interactive environments use simple line input so the
// prompt (auth>) is always visible.
func useAdvancedPrompt() bool {
	if os.Getenv("SIMPLE_CLI") != "" {
		return false
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return false
	}
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func (a *App) commandSuggestions(in prompt.Document) []prompt.Suggest {
	commands := a.availableCommands()
	s := make([]prompt.Suggest, len(commands))
	for i, c := range commands {
		s[i] = prompt.Suggest{Text: c, Description: ""}
	}
	return prompt.FilterHasPrefix(s, in.GetWordBeforeCursor(), true)
}

func (a *App) availableCommands() []string {
	if a.isLoggedIn() {
		return []string{"whoami", "enable-2fa", "disable-2fa", "logout", "help", "exit"}
	}
	return []string{"register", "login", "help", "exit"}
}

func (a *App) handleCommand(ctx context.Context, cmd string, parts []string) bool {
	switch cmd {
	case "help":
		a.showHelp()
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
		fmt.Printf("Unknown command: %s. Type 'help' for available commands.\n", cmd)
	}
	return true
}

func (a *App) showHelp() {
	fmt.Println("\nAvailable commands:")
	if a.isLoggedIn() {
		fmt.Println("  whoami       - Show current user details")
		fmt.Println("  enable-2fa   - Enable TOTP-based two-factor authentication")
		fmt.Println("  disable-2fa  - Disable two-factor authentication")
		fmt.Println("  logout       - End current session")
		fmt.Println("  help         - Show this help message")
		fmt.Println("  exit         - Quit the program")
	} else {
		fmt.Println("  register     - Create a new user account")
		fmt.Println("  login        - Log in with username and password")
		fmt.Println("  help         - Show this help message")
		fmt.Println("  exit         - Quit the program")
	}
	fmt.Println()
}

func (a *App) cmdRegister(ctx context.Context) {
	if a.isLoggedIn() {
		fmt.Println("Error: You are already logged in. Log out first.")
		return
	}

	username := a.prompt("Username: ")
	password := a.promptPassword("Password: ")
	confirm := a.promptPassword("Confirm password: ")

	if password != confirm {
		fmt.Println("Error: Passwords do not match.")
		return
	}

	user, err := a.auth.Register(ctx, username, password)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("Success: Account '%s' created. You can now log in.\n", user.Username)
}

func (a *App) cmdLogin(ctx context.Context) {
	if a.isLoggedIn() {
		fmt.Println("Error: You are already logged in. Log out first.")
		return
	}

	username := a.prompt("Username: ")
	password := a.promptPassword("Password: ")

	result, err := a.auth.Login(ctx, username, password)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	if result.NeedsTOTP {
		a.pendingTOTP = result.User
		code := a.prompt("TOTP code: ")
		session, err := a.auth.VerifyTOTP(ctx, result.User, code)
		if err != nil {
			a.pendingTOTP = nil
			fmt.Printf("Error: %v\n", err)
			return
		}
		a.setSession(session, result.User)
	} else {
		a.setSession(result.Session, result.User)
	}

	a.displayUserDetails()
}

func (a *App) cmdWhoami(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	user, session, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err != nil {
		a.clearSession()
		fmt.Printf("Error: %v\n", err)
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
		fmt.Printf("Error: %v\n", err)
		return
	}

	if user.TOTPEnabled {
		fmt.Println("Error: Two-factor authentication is already enabled.")
		return
	}

	setup, err := a.auth.PrepareEnableTOTP(user.Username)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Println("\nScan this secret into Google Authenticator (or compatible app):")
	fmt.Printf("  Secret: %s\n", setup.Secret)
	fmt.Printf("  URI:    %s\n", setup.URI)
	fmt.Println("\nEnter the 6-digit code from your authenticator to confirm:")

	code := a.prompt("TOTP code: ")
	if err := a.auth.ConfirmEnableTOTP(ctx, user.ID, setup.Secret, code); err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	// Refresh user state
	refreshed, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err == nil {
		a.user = refreshed
	}

	fmt.Println("Success: Two-factor authentication enabled.")
}

func (a *App) cmdDisable2FA(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	user, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err != nil {
		a.clearSession()
		fmt.Printf("Error: %v\n", err)
		return
	}

	if !user.TOTPEnabled {
		fmt.Println("Error: Two-factor authentication is not enabled.")
		return
	}

	password := a.promptPassword("Enter your password to confirm: ")
	if err := a.auth.DisableTOTP(ctx, user.ID, password); err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	refreshed, _, err := a.auth.ValidateSession(ctx, a.sessionID)
	if err == nil {
		a.user = refreshed
	}

	fmt.Println("Success: Two-factor authentication disabled.")
}

func (a *App) cmdLogout(ctx context.Context) {
	if !a.requireLogin() {
		return
	}

	if err := a.auth.Logout(ctx, a.sessionID); err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	a.clearSession()
	fmt.Println("Success: Logged out.")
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
		fmt.Println("Error: You must be logged in. Use 'login' first.")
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
			fmt.Printf("Error reading input: %v\n", err)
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
		fmt.Printf("Error reading password: %v\n", err)
		return ""
	}
	return strings.TrimSpace(string(bytePassword))
}
