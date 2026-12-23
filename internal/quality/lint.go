package main

// Keep the lint package scope shared by make lint and canonical quality.
func runLint() error {
	// Keep the pinned tool and full root-module scope required by canonical quality.
	return runCommand("go", "run", "github.com/mgechev/revive@v1.15.0", "-formatter", "friendly", "./...")
}
