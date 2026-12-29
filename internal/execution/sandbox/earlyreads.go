package sandbox

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// EarlyReadsEnv lets the orders of Laravel start when the application reads, as it starts, a table that its
	// migrations have not created yet.
	EarlyReadsEnv = "BUNJI_EARLY_READS"

	earlyReadsName = "early-reads.php"
	earlyReadsIni  = "early-reads.ini"
	earlyReadsDir  = "/etc/bunji/php/"
	phpScanDir     = "PHP_INI_SCAN_DIR"
)

//go:embed early-reads.php
var earlyReadsHook []byte

// allowEarlyReads loads the hook of EarlyReadsEnv in the components that have it. PHP reads the folder after its own.
func allowEarlyReads(workDir string, env map[string]map[string]string) error {
	files := map[string][]byte{earlyReadsName: earlyReadsHook,
		earlyReadsIni: []byte("auto_prepend_file=" + earlyReadsDir + earlyReadsName + "\n")}
	for _, vars := range env {
		if vars[EarlyReadsEnv] == "" {
			continue
		}
		vars[phpScanDir] = ":" + earlyReadsDir
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(workDir, name), text, 0o644); err != nil {
				return fmt.Errorf("sandbox: write %s: %w", name, err)
			}
		}
	}
	return nil
}
