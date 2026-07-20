package logind

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// probeACPICLosed reads the kernel's ACPI lid switch state from
// /proc/acpi/button/lid/&#42;/state. It exists as a fallback for systems whose
// logind is too old to expose the LidClosed D-Bus property.
func probeACPICLosed() (bool, error) {
	paths, err := filepath.Glob("/proc/acpi/button/lid/*/state")
	if err != nil || len(paths) == 0 {
		return false, fmt.Errorf("no ACPI lid state files found")
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		return false, err
	}
	// Format: "state:      open" or "state:      closed".
	fields := strings.Fields(string(data))
	if len(fields) != 2 || fields[0] != "state:" {
		return false, fmt.Errorf("unexpected ACPI lid state format in %s", paths[0])
	}
	return fields[1] == "closed", nil
}
