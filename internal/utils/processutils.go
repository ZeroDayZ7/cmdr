package utils

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// #region ProcessInfo
// Represents basic information about a process.
type ProcessInfo struct {
	PID  string
	Name string
}

// #region AskConfirmation
// Prompts user for yes/no confirmation.
func AskConfirmation(message string) bool {
	reader := bufio.NewReader(os.Stdin)
	return AskConfirmationWithStreams(message, reader, os.Stdout)
}

// AskConfirmationWithStreams prompts for a yes/no response. For multiple
// confirmations on the same input, callers should pass a shared *bufio.Reader
// so buffered lines are not lost between calls.
func AskConfirmationWithStreams(message string, in io.Reader, out io.Writer) bool {
	reader, ok := in.(*bufio.Reader)
	if !ok {
		reader = bufio.NewReader(in)
	}
	for {
		if _, err := fmt.Fprintf(out, "%s (no/yes) [default no]: ", message); err != nil {
			return false
		}
		input, err := reader.ReadString('\n')
		if err != nil && len(input) == 0 {
			return false
		}
		input = strings.TrimSpace(strings.ToLower(input))
		switch input {
		case "", "no":
			return false
		case "yes":
			return true
		default:
			if _, err := fmt.Fprintln(out, "Please enter 'yes' or 'no'."); err != nil {
				return false
			}
		}
	}
}

var runProcessCommand = runCommand

// #region terminateProcess
// Kills the process by PID, using the appropriate command for the OS.
func TerminateProcess(pid string, osType string) error {
	return TerminateProcessWithStreams(pid, osType, os.Stdout)
}

func TerminateProcessWithStreams(pid string, osType string, out io.Writer) error {
	var cmdArgs []string
	var name string

	if osType == "windows" {
		name = "taskkill"
		cmdArgs = []string{"/PID", pid, "/F"}
	} else {
		name = "kill"
		cmdArgs = []string{"-9", pid}
	}

	if _, err := runProcessCommand(name, cmdArgs...); err != nil {
		return fmt.Errorf("failed to terminate process %s: %w", pid, err)
	}
	if _, err := fmt.Fprintf(out, "Process %s terminated.\n", pid); err != nil {
		return fmt.Errorf("write termination result: %w", err)
	}
	return nil
}

// GetPIDsByPort returns all processes listening on the requested local port.
func GetPIDsByPort(port int) ([]string, error) {
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d: must be between 1 and 65535", port)
	}

	if runtime.GOOS == "windows" {
		return getWindowsPIDsByPort(port, runProcessCommand)
	}

	out, err := runProcessCommand("lsof", "-i", fmt.Sprintf(":%d", port), "-t")
	if err != nil {
		return nil, fmt.Errorf("run lsof: %w", err)
	}
	return parsePIDLines(out), nil
}

func getWindowsPIDsByPort(port int, run func(string, ...string) ([]byte, error)) ([]string, error) {
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d: must be between 1 and 65535", port)
	}
	out, err := run("netstat", "-ano")
	if err != nil {
		return nil, fmt.Errorf("run netstat: %w", err)
	}
	return parseWindowsNetstatListenerPIDs(out, port)
}

// GetPIDByPort preserves the original single-result API and returns the first
// matching process when multiple listeners share a port.
func GetPIDByPort(port int) (string, error) {
	pids, err := GetPIDsByPort(port)
	if err != nil || len(pids) == 0 {
		return "", err
	}
	return pids[0], nil
}

func parseWindowsNetstatListenerPIDs(output []byte, port int) ([]string, error) {
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d: must be between 1 and 65535", port)
	}
	seen := make(map[string]struct{})
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") || !strings.EqualFold(fields[len(fields)-2], "LISTENING") {
			continue
		}
		localPort, ok := endpointPort(fields[1])
		if !ok || localPort != port {
			continue
		}
		pid, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil || pid < 1 {
			continue
		}
		seen[strconv.Itoa(pid)] = struct{}{}
	}
	return sortedPIDs(seen), nil
}

func endpointPort(endpoint string) (int, bool) {
	separator := strings.LastIndexByte(endpoint, ':')
	if separator <= 0 || separator == len(endpoint)-1 {
		return 0, false
	}
	port, err := strconv.Atoi(endpoint[separator+1:])
	if err != nil || port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

func parsePIDLines(output []byte) []string {
	seen := make(map[string]struct{})
	for _, line := range strings.Fields(string(output)) {
		pid, err := strconv.Atoi(line)
		if err == nil && pid > 0 {
			seen[strconv.Itoa(pid)] = struct{}{}
		}
	}
	return sortedPIDs(seen)
}

func sortedPIDs(seen map[string]struct{}) []string {
	pids := make([]string, 0, len(seen))
	for pid := range seen {
		pids = append(pids, pid)
	}
	sort.Slice(pids, func(i, j int) bool {
		left, _ := strconv.Atoi(pids[i])
		right, _ := strconv.Atoi(pids[j])
		return left < right
	})
	return pids
}

// #region GetProcessesByName
// Returns a list of processes matching the given name.
func GetProcessesByName(name string) ([]ProcessInfo, error) {
	var processes []ProcessInfo

	if runtime.GOOS == "windows" {
		out, err := runCommand("tasklist", "/FO", "LIST")
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(out), "\n")
		for i := range lines {
			line := strings.TrimSpace(lines[i])
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "Image Name:") &&
				strings.Contains(strings.ToLower(line), strings.ToLower(name)) {
				image := strings.TrimSpace(strings.TrimPrefix(line, "Image Name:"))
				if i+1 < len(lines) {
					next := strings.TrimSpace(lines[i+1])
					if after, ok := strings.CutPrefix(next, "PID:"); ok {
						pid := strings.TrimSpace(after)
						processes = append(processes, ProcessInfo{PID: pid, Name: image})
					}
				}
			}
		}
		return processes, nil
	}

	out, err := runCommand("pgrep", "-fl", name)
	if err != nil || len(out) == 0 {
		return nil, nil
	}

	lines := strings.SplitSeq(strings.TrimSpace(string(out)), "\n")
	for line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		processes = append(processes, ProcessInfo{
			PID:  fields[0],
			Name: strings.Join(fields[1:], " "),
		})
	}
	return processes, nil
}

// #region ShowProcessInfo
// displays detailed information about a process.
func ShowProcessInfo(pid string, osType string) {
	_ = ShowProcessInfoWithStreams(pid, osType, os.Stdout)
}

func ShowProcessInfoWithStreams(pid string, osType string, out io.Writer) error {
	if out == nil {
		out = os.Stdout
	}
	var cmdArgs []string
	var name string

	if osType == "windows" {
		name = "tasklist"
		cmdArgs = []string{"/FI", fmt.Sprintf("PID eq %s", pid), "/FO", "LIST"}
	} else {
		name = "ps"
		cmdArgs = []string{"-p", pid, "-o", "pid,ppid,user,%cpu,%mem,etime,cmd"}
	}

	output, err := runProcessCommand(name, cmdArgs...)
	if err != nil {
		return err
	}
	if _, err := out.Write(output); err != nil {
		return fmt.Errorf("write process information: %w", err)
	}
	return nil
}

// #region runCommand
// helper function to execute a command and return output or error.
func runCommand(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	return cmd.Output()
}
