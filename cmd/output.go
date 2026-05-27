package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"
)

var outputFormat = "table"
var quietMode bool

func printOutput(w io.Writer, headers []string, rows [][]string, jsonData any) error {
	if outputFormat == "json" {
		b, err := json.MarshalIndent(jsonData, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "%s\n", string(b))
		return err
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if len(headers) > 0 {
		fmt.Fprintln(tw, strings.Join(headers, "\t"))
	}
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	return tw.Flush()
}

func printMutationResult(w io.Writer, summary string, jsonData any) error {
	if outputFormat == "json" {
		b, err := json.MarshalIndent(jsonData, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(w, "%s\n", string(b))
		return err
	}
	_, err := fmt.Fprintf(w, "%s\n", summary)
	return err
}

func confirmDestructive(w io.Writer, r io.Reader, prompt string, yes bool) error {
	if yes {
		return nil
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(w, "Use --yes to confirm destructive operations in non-interactive mode")
		return fmt.Errorf("--yes required in non-interactive mode")
	}

	fmt.Fprint(w, prompt)
	reader := bufio.NewReader(r)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	line = strings.TrimSpace(line)
	if line == "y" || line == "Y" {
		return nil
	}
	return fmt.Errorf("aborted")
}
