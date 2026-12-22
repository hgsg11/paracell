package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hgsg11/paracell/internal/engine/adapter/logging"
	"github.com/hgsg11/paracell/internal/engine/adapter/output"
	"github.com/hgsg11/paracell/internal/engine/adapter/system"
	viewadapter "github.com/hgsg11/paracell/internal/engine/adapter/view"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

var (
	runView      = viewadapter.Run
	runEnterRoot = func(ctx context.Context, uc usecase.EnterRootWorkspaceUseCase) error {
		return uc.Execute(ctx)
	}
	runExit = func(ctx context.Context, uc usecase.ExitWorkspaceUseCase) error {
		return uc.Execute(ctx)
	}
	runEnterCmd = func(ctx context.Context, uc usecase.EnterCellUseCase, cellName string) (*exec.Cmd, error) {
		return uc.Execute(ctx, usecase.EnterCellInput{Cell: cellName})
	}
	runFork = func(ctx context.Context, uc usecase.ForkCellUseCase, input usecase.ForkCellInput) (cell.CommanderCell, error) {
		return uc.Execute(ctx, input)
	}
	runClean = func(ctx context.Context, uc usecase.CleanCellUseCase, cellName string) error {
		return uc.Execute(ctx, usecase.CleanCellInput{Cell: cellName})
	}
)

type CommandKind string

const AppName = "paracell"

const (
	CommandInit    CommandKind = "init"
	CommandFork    CommandKind = "fork"
	CommandClean   CommandKind = "clean"
	CommandList    CommandKind = "ls"
	CommandPending CommandKind = "pending"
	CommandReady   CommandKind = "ready"
	CommandQueue   CommandKind = "queue"
	CommandPlanned CommandKind = "planned"
	CommandDequeue CommandKind = "dequeue"
	CommandStart   CommandKind = "start"
	CommandEnter   CommandKind = "enter"
	CommandDone    CommandKind = "done"
	CommandAbandon CommandKind = "abandon"
	CommandRoot    CommandKind = "root"
	CommandExit    CommandKind = "exit"
	CommandView    CommandKind = "view"
	CommandVersion CommandKind = "version"
	CommandHelp    CommandKind = "help"
)

const usage = "usage: paracell [init|fork|queue|planned|dequeue|start|enter|done|abandon|ls|view|clean|pending|ready|exit|version|help]\n"

const (
	forkUsage  = "usage: paracell fork <issue> --template <template> [--prefix <prefix>] [--command <command>]"
	queueUsage = "usage: paracell queue <issue> --title <title> --template <template> [--prefix <prefix>] [--command <command>]"
	enterUsage = "usage: paracell enter <issue> -- <command> [args...]"
)

const enterFailureExitCode = 125

var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

type Command struct {
	Kind       CommandKind
	Issue      string
	Template   string
	Prefix     string
	Command    string
	Cell       string
	Force      bool
	Headless   bool
	PathPrefix string
	Title      *string
	CellArgs   []string
}

func ParseCommand(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{Kind: CommandRoot}, nil
	}
	switch args[0] {
	case "--version":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell --version")
		}
		return Command{Kind: CommandVersion}, nil
	case "--help", "-h", "help":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell help")
		}
		return Command{Kind: CommandHelp}, nil
	case "init":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell init")
		}
		return Command{Kind: CommandInit}, nil
	case "ls":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell ls")
		}
		return Command{Kind: CommandList}, nil
	case "view":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell view")
		}
		return Command{Kind: CommandView}, nil
	case "pending":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell pending")
		}
		return Command{Kind: CommandPending}, nil
	case "ready":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell ready")
		}
		return Command{Kind: CommandReady}, nil
	case "done":
		if len(args) != 2 || args[1] == "" {
			return Command{}, errors.New("usage: paracell done <issue>")
		}
		return Command{Kind: CommandDone, Issue: args[1]}, nil
	case "abandon":
		if len(args) != 2 || args[1] == "" {
			return Command{}, errors.New("usage: paracell abandon <issue>")
		}
		return Command{Kind: CommandAbandon, Issue: args[1]}, nil
	case "exit":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell exit")
		}
		return Command{Kind: CommandExit}, nil
	case "version":
		if len(args) != 1 {
			return Command{}, errors.New("usage: paracell version")
		}
		return Command{Kind: CommandVersion}, nil
	case "fork":
		return parseForkCommand(args)
	case "queue":
		return parseQueueCommand(args)
	case "planned":
		if len(args) > 2 {
			return Command{}, errors.New("usage: paracell planned [prefix]")
		}
		cmd := Command{Kind: CommandPlanned}
		if len(args) == 2 {
			cmd.PathPrefix = args[1]
		}
		return cmd, nil
	case "dequeue":
		if len(args) != 2 || args[1] == "" {
			return Command{}, errors.New("usage: paracell dequeue <issue>")
		}
		return Command{Kind: CommandDequeue, Issue: args[1]}, nil
	case "start":
		if len(args) < 2 || len(args) > 3 || args[1] == "" || (len(args) == 3 && args[2] != "--headless") {
			return Command{}, errors.New("usage: paracell start <issue> [--headless]")
		}
		return Command{Kind: CommandStart, Issue: args[1], Headless: len(args) == 3}, nil
	case "enter":
		if len(args) < 4 || args[1] == "" || args[2] != "--" || args[3] == "" {
			return Command{}, errors.New(enterUsage)
		}
		return Command{Kind: CommandEnter, Issue: args[1], CellArgs: append([]string(nil), args[3:]...)}, nil
	case "clean":
		if len(args) != 2 && !(len(args) == 3 && args[2] == "--force") {
			return Command{}, errors.New("usage: paracell clean <cell> [--force]")
		}
		return Command{Kind: CommandClean, Cell: args[1], Force: len(args) == 3}, nil
	default:
		return Command{}, fmt.Errorf("unsupported command %q", args[0])
	}
}

func parseForkCommand(args []string) (Command, error) {
	if len(args) < 4 || args[1] == "" || (len(args)-2)%2 != 0 {
		return Command{}, errors.New(forkUsage)
	}
	cmd := Command{Kind: CommandFork, Issue: args[1]}
	seen := map[string]bool{}
	for i := 2; i < len(args); i += 2 {
		option, value := args[i], args[i+1]
		if seen[option] {
			return Command{}, errors.New(forkUsage)
		}
		seen[option] = true
		switch option {
		case "--template":
			if value == "" {
				return Command{}, errors.New(forkUsage)
			}
			cmd.Template = value
		case "--prefix":
			if value == "" {
				return Command{}, errors.New(forkUsage)
			}
			cmd.Prefix = value
		case "--command":
			cmd.Command = value
		default:
			return Command{}, errors.New(forkUsage)
		}
	}
	if cmd.Template == "" {
		return Command{}, errors.New(forkUsage)
	}
	return cmd, nil
}

func parseQueueCommand(args []string) (Command, error) {
	if len(args) < 4 || args[1] == "" || (len(args)-2)%2 != 0 {
		return Command{}, errors.New(queueUsage)
	}
	cmd := Command{Kind: CommandQueue, Issue: args[1]}
	seen := map[string]bool{}
	for i := 2; i < len(args); i += 2 {
		option, value := args[i], args[i+1]
		if seen[option] {
			return Command{}, errors.New(queueUsage)
		}
		seen[option] = true
		switch option {
		case "--template":
			if value == "" {
				return Command{}, errors.New(queueUsage)
			}
			cmd.Template = value
		case "--prefix":
			if value == "" {
				return Command{}, errors.New(queueUsage)
			}
			cmd.Prefix = value
		case "--command":
			cmd.Command = value
		case "--title":
			title := value
			cmd.Title = &title
		default:
			return Command{}, errors.New(queueUsage)
		}
	}
	if cmd.Template == "" || cmd.Title == nil {
		return Command{}, errors.New(queueUsage)
	}
	return cmd, nil
}

func Run(ctx context.Context, args []string) int {
	workdir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return failureExitCode(args)
	}
	exitCode, err := run(ctx, args, workdir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	return exitCode
}

func failureExitCode(args []string) int {
	if len(args) > 0 && args[0] == string(CommandEnter) {
		return enterFailureExitCode
	}
	return 1
}

func run(ctx context.Context, args []string, workdir string) (exitCode int, runErr error) {
	invocationWorkdir := workdir
	workdir = projectRootForWorkdir(workdir)
	logPath := filepath.Join(workdir, ".paracell", "logs", "paracell.log")
	cmd, err := ParseCommand(args)
	if err != nil {
		logger := logging.NewFile(logPath)
		return failureExitCode(args), errors.Join(err, logger.Write(logging.LevelError, "paracell", "command parse failed: "+err.Error()))
	}
	logger := logging.NewFile(logPath)
	if cmd.Kind == CommandView {
		logger = logging.New(logPath)
	}
	if err := logger.Write(logging.LevelInfo, "paracell", "command "+string(cmd.Kind)+" started"); err != nil {
		return failureExitCode(args), err
	}
	cellCommandStarted := false
	defer func() {
		if runErr != nil {
			runErr = errors.Join(runErr, logger.Write(logging.LevelError, "paracell", "command "+string(cmd.Kind)+" failed: "+runErr.Error()))
			return
		}
		if err := logger.Write(logging.LevelInfo, "paracell", "command "+string(cmd.Kind)+" completed"); err != nil {
			runErr = err
			if !cellCommandStarted {
				exitCode = failureExitCode(args)
			}
		}
	}()
	runner := system.LoggingRunner{Dir: workdir, Logger: logger, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	engine := NewEngine(workdir, runner)
	if cmd.Kind == CommandEnter {
		output, err := engine.RunTicketCommand.Execute(ctx, usecase.RunTicketCommandInput{Issue: cmd.Issue, Command: cmd.CellArgs})
		cellCommandStarted = output.Started
		if !cellCommandStarted {
			return failureExitCode(args), err
		}
		return output.ExitCode, err
	}
	if err := dispatchCommand(ctx, cmd, engine, logger, workdir, invocationWorkdir); err != nil {
		return failureExitCode(args), err
	}
	return 0, nil
}

func dispatchCommand(ctx context.Context, cmd Command, engine Engine, logger *logging.Logger, workdir string, invocationWorkdir string) error {
	quietRunner := system.LoggingRunner{Dir: workdir, Logger: logger}
	switch cmd.Kind {
	case CommandVersion:
		return writeCLIOutput(logger, formatVersion())
	case CommandHelp:
		return writeCLIOutput(logger, usage)
	case CommandInit:
		_, err := engine.Init.Execute(ctx)
		return err
	case CommandList:
		cells, err := engine.CellViews.ListCellViews(ctx)
		if err != nil {
			return err
		}
		queue, err := engine.QueueViews.ListQueueViews(ctx)
		if err != nil {
			return err
		}
		list := output.FormatCellList(cells)
		if waiting := output.FormatWaitingQueue(queue); waiting != "" {
			list += "\n" + waiting
		}
		return writeCLIOutput(logger, list)
	case CommandQueue:
		result, err := engine.Enqueue.Execute(ctx, usecase.EnqueueCellInput{
			Issue: cmd.Issue, Title: *cmd.Title, Template: cmd.Template, Prefix: cmd.Prefix, Command: cmd.Command,
		})
		if err != nil {
			return err
		}
		return writeCLIOutput(logger, output.FormatEnqueueResult(cmd.Issue, result.BlockedBy))
	case CommandPlanned:
		paths, err := engine.QueueViews.ListPlannedPaths(ctx, cmd.PathPrefix)
		if err != nil {
			return err
		}
		return writeCLIOutput(logger, output.FormatPlannedPaths(paths))
	case CommandDequeue:
		return engine.Dequeue.Execute(ctx, usecase.DequeueCellInput{Issue: cmd.Issue})
	case CommandStart:
		result, err := engine.Start.Execute(ctx, usecase.StartTicketInput{Issue: cmd.Issue, Headless: cmd.Headless})
		if err != nil {
			return err
		}
		return writeCLIOutput(logger, output.FormatStartResult(cmd.Issue, result.Started))
	case CommandPending:
		cellName, err := currentCell(invocationWorkdir)
		if err != nil {
			return err
		}
		_, err = engine.MarkPending.Execute(ctx, usecase.MarkCellPendingInput{Cell: cellName})
		return err
	case CommandReady:
		cellName, err := currentCell(invocationWorkdir)
		if err != nil {
			return err
		}
		_, err = NewEngine(workdir, quietRunner).MarkReady.Execute(ctx, usecase.MarkCellReadyInput{Cell: cellName})
		return err
	case CommandDone:
		return engine.Done.Execute(ctx, usecase.DoneTicketInput{Issue: cmd.Issue})
	case CommandAbandon:
		return engine.Abandon.Execute(ctx, usecase.AbandonTicketInput{Issue: cmd.Issue})
	case CommandRoot:
		return runEnterRoot(ctx, engine.EnterRoot)
	case CommandExit:
		return runExit(ctx, engine.Exit)
	case CommandView:
		viewLogger := logger
		viewEngine := NewEngine(workdir, system.LoggingRunner{Dir: workdir, Logger: viewLogger})
		interactiveViewEngine := NewEngine(workdir, system.LoggingRunner{Dir: workdir, Logger: viewLogger, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
		viewContext := viewadapter.WithLogger(ctx, viewLogger)
		loaded, err := engine.Config.Load(ctx)
		if err != nil {
			return err
		}
		tickets, err := engine.TicketViews.ListTicketViews(ctx)
		if err != nil {
			return err
		}
		names, err := loaded.SelectableNames()
		if err != nil {
			return err
		}
		_, err = runView(viewContext, tickets, names, os.Getenv("PARACELL_CELL"), func() ([]query.TicketView, error) {
			return engine.TicketViews.ListTicketViews(ctx)
		}, func(cellName string) tea.Cmd {
			cmd, err := runEnterCmd(ctx, viewEngine.EnterCell, cellName)
			if err != nil {
				return viewadapter.EnterFailureCmd(cellName, err)
			}
			return viewadapter.EnterLoggedProcessCmd(cellName, cmd, viewLogger)
		}, func() error {
			return runEnterRoot(ctx, interactiveViewEngine.EnterRoot)
		}, func(cellName string) error {
			return runClean(ctx, viewEngine.Clean, cellName)
		}, func(issue string) error {
			return viewEngine.Done.Execute(ctx, usecase.DoneTicketInput{Issue: issue})
		}, func(issue string) error {
			return viewEngine.Abandon.Execute(ctx, usecase.AbandonTicketInput{Issue: issue})
		}, func(issue string, template string) tea.Cmd {
			return func() tea.Msg {
				_, err := runFork(ctx, viewEngine.Fork, usecase.ForkCellInput{Issue: issue, Template: template})
				return viewadapter.ForkResultCmd(err)()
			}
		})
		if err != nil {
			return err
		}
		return nil
	case CommandFork:
		_, err := engine.Fork.Execute(ctx, usecase.ForkCellInput{Issue: cmd.Issue, Template: cmd.Template, Prefix: cmd.Prefix, Command: cmd.Command})
		return err
	case CommandClean:
		return engine.Clean.Execute(ctx, usecase.CleanCellInput{Cell: cmd.Cell})
	default:
		return fmt.Errorf("unsupported command %q", cmd.Kind)
	}
}

func formatVersion() string {
	return fmt.Sprintf("%s %s\ncommit: %s\nbuilt: %s\n", AppName, Version, Commit, BuildDate)
}

func currentCell(workdir string) (string, error) {
	name := os.Getenv("PARACELL_CELL")
	if name != "" {
		return name, nil
	}
	if name, _, ok := cellForWorkdir(workdir); ok {
		return name, nil
	}
	return "", errors.New("PARACELL_CELL is required")
}

func projectRootForWorkdir(workdir string) string {
	if root := os.Getenv("PARACELL_ROOT"); root != "" {
		if abs, err := filepath.Abs(root); err == nil {
			return abs
		}
		return filepath.Clean(root)
	}
	if _, root, ok := cellForWorkdir(workdir); ok {
		return root
	}
	return workdir
}

// cellForWorkdir finds the Cell directory .paracell/cells/<cell> that contains
// workdir, and returns the Cell name and the project root, the parent of
// .paracell. The nearest such ancestor wins.
func cellForWorkdir(workdir string) (string, string, bool) {
	for dir := filepath.Clean(workdir); ; dir = filepath.Dir(dir) {
		cellsDir := filepath.Dir(dir)
		paracellDir := filepath.Dir(cellsDir)
		if filepath.Base(cellsDir) == "cells" && filepath.Base(paracellDir) == ".paracell" && dir != cellsDir {
			return filepath.Base(dir), filepath.Dir(paracellDir), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false
		}
	}
}

func writeCLIOutput(logger *logging.Logger, value string) error {
	content := strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
	var logErr error
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		logErr = errors.Join(logErr, logger.Write(logging.LevelInfo, "paracell", "stdout: "+strings.TrimSuffix(line, "\r")))
	}
	_, outputErr := os.Stdout.WriteString(value)
	return errors.Join(outputErr, logErr)
}
