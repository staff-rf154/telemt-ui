package cli

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/config"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

const userUsage = `Использование:
  telemt-ui user add <username> [--role admin|viewer] [--password-stdin]
  telemt-ui user list
  telemt-ui user help
`

// UserMain dispatches the "user" subcommands.
func UserMain(args []string, stdout, stderr io.Writer, logger *log.Logger) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, userUsage)
		return 2
	}
	switch args[0] {
	case "add":
		return userAdd(args[1:], stdout, stderr, logger)
	case "list":
		return userList(args[1:], stdout, stderr, logger)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, userUsage)
		return 0
	default:
		fmt.Fprintf(stderr, "неизвестная подкоманда %q\n\n%s", args[0], userUsage)
		return 2
	}
}

func openStore(logger *log.Logger) (*store.Store, *config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := store.Open(ctx, cfg.DBPath, store.Options{Logf: logger.Printf})
	if err != nil {
		return nil, nil, err
	}
	return st, cfg, nil
}

func userAdd(args []string, stdout, stderr io.Writer, logger *log.Logger) int {
	role := "viewer"
	passwordStdin := false
	passwordFlag := ""
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--role" || arg == "-role":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "не указано значение для --role")
				return 2
			}
			i++
			role = args[i]
		case strings.HasPrefix(arg, "--role="):
			role = strings.TrimPrefix(arg, "--role=")
		case arg == "--password-stdin":
			passwordStdin = true
		case arg == "--password" || arg == "-password":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "не указано значение для --password")
				return 2
			}
			i++
			passwordFlag = args[i]
		case strings.HasPrefix(arg, "--password="):
			passwordFlag = strings.TrimPrefix(arg, "--password=")
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, userUsage)
			return 0
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "неизвестный флаг %q\n\n%s", arg, userUsage)
			return 2
		default:
			positional = append(positional, arg)
		}
	}

	if len(positional) != 1 {
		fmt.Fprint(stderr, userUsage)
		return 2
	}
	username := strings.TrimSpace(positional[0])
	if username == "" {
		fmt.Fprintln(stderr, "пустое имя пользователя")
		return 2
	}
	if role != "admin" && role != "viewer" {
		fmt.Fprintf(stderr, "недопустимая роль %q (admin|viewer)\n", role)
		return 2
	}

	password, err := readPassword(passwordStdin, passwordFlag, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "ошибка чтения пароля: %v\n", err)
		return 1
	}
	if err := auth.ValidatePassword(password); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		fmt.Fprintf(stderr, "ошибка хэширования пароля: %v\n", err)
		return 1
	}

	st, _, err := openStore(logger)
	if err != nil {
		fmt.Fprintf(stderr, "ошибка открытия БД: %v\n", err)
		return 1
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = st.Close(ctx)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	user, err := st.CreateUser(ctx, username, hash, role)
	if err != nil {
		fmt.Fprintf(stderr, "не удалось создать пользователя: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "пользователь %q создан (роль %s)\n", user.Username, user.Role)
	return 0
}

func userList(args []string, stdout, stderr io.Writer, logger *log.Logger) int {
	if len(args) != 0 {
		fmt.Fprint(stderr, userUsage)
		return 2
	}
	st, _, err := openStore(logger)
	if err != nil {
		fmt.Fprintf(stderr, "ошибка открытия БД: %v\n", err)
		return 1
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = st.Close(ctx)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	users, err := st.ListUsers(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "ошибка чтения пользователей: %v\n", err)
		return 1
	}
	for _, u := range users {
		fmt.Fprintf(stdout, "%s\t%s\n", u.Username, u.Role)
	}
	return 0
}

func readPassword(fromStdin bool, inline string, stdout, stderr io.Writer) (string, error) {
	if fromStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\r\n"), nil
	}
	if inline != "" {
		return inline, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("stdin не является терминалом; используйте --password-stdin")
	}
	fmt.Fprint(stdout, "Пароль: ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(stdout)
	if err != nil {
		return "", err
	}
	fmt.Fprint(stdout, "Повторите пароль: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(stdout)
	if err != nil {
		return "", err
	}
	if string(first) != string(second) {
		return "", fmt.Errorf("пароли не совпадают")
	}
	return string(first), nil
}
