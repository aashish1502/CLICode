package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/aashish1502/clicode/internal/config"
	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/screens"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if logFile, err := config.OpenLog(); err == nil {
		defer logFile.Close()
		log.SetOutput(logFile)
	} else {
		log.SetOutput(io.Discard) // the default is the terminal, over the app
	}

	router := screens.NewRouter()

	restoreWindow := design.WindowBackground()
	// Without the mouse, some terminals use the wheel to scroll past the app and
	// back into the shell.
	p := tea.NewProgram(router, tea.WithAltScreen(), tea.WithMouseCellMotion())
	final, runErr := p.Run()
	fmt.Print(restoreWindow)

	// Only a normal exit counts as one. After an error the run is left open, so
	// the next start can tell something went wrong.
	if r, ok := final.(screens.Router); ok && runErr == nil {
		if err := r.Shutdown(); err != nil {
			log.Printf("shutting down: %v", err)
		}
	}

	// Closed explicitly rather than with defer: os.Exit below would skip a
	// deferred call, and the database should be released either way.
	if err := router.Close(); err != nil {
		log.Printf("closing the catalog: %v", err)
	}

	if runErr != nil {
		fmt.Printf("Error running CLICode: %v\n", runErr)
		os.Exit(1)
	}
}
