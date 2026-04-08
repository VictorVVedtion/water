package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

// Format represents the output format type.
type Format string

const (
	FormatJSON  Format = "json"
	FormatTable Format = "table"
	FormatCSV   Format = "csv"
	FormatRaw   Format = "raw"
)

// Writer handles formatted output.
type Writer struct {
	format Format
	out    io.Writer
}

// NewWriter creates an output writer with the specified format.
func NewWriter(format string) *Writer {
	f := FormatJSON
	switch strings.ToLower(format) {
	case "table":
		f = FormatTable
	case "csv":
		f = FormatCSV
	case "raw":
		f = FormatRaw
	}
	return &Writer{format: f, out: os.Stdout}
}

// JSON writes a single JSON line (NDJSON).
func (w *Writer) JSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w.out, string(data))
	return err
}

// Table writes data as a formatted table.
func (w *Writer) Table(headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w.out, 0, 4, 2, ' ', 0)

	// Header
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	// Separator
	seps := make([]string, len(headers))
	for i, h := range headers {
		seps[i] = strings.Repeat("─", max(len(h), 4))
	}
	fmt.Fprintln(tw, strings.Join(seps, "\t"))

	// Rows
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}

	return tw.Flush()
}

// Line writes a single line.
func (w *Writer) Line(format string, args ...any) {
	fmt.Fprintf(w.out, format+"\n", args...)
}

// Raw writes raw bytes.
func (w *Writer) Raw(data []byte) error {
	_, err := w.out.Write(data)
	return err
}

// Error writes an error in the appropriate format.
func (w *Writer) Error(err error) {
	if w.format == FormatJSON {
		w.JSON(map[string]string{"error": err.Error()})
	} else {
		fmt.Fprintf(os.Stderr, "error: %s\n", err)
	}
}

// WriteItems writes items as NDJSON (one JSON object per line) or table.
func (w *Writer) WriteItems(items []map[string]any, headers []string) error {
	switch w.format {
	case FormatJSON:
		for _, item := range items {
			if err := w.JSON(item); err != nil {
				return err
			}
		}
	case FormatTable:
		rows := make([][]string, 0, len(items))
		for _, item := range items {
			row := make([]string, len(headers))
			for i, h := range headers {
				if v, ok := item[h]; ok {
					row[i] = fmt.Sprintf("%v", v)
				}
			}
			rows = append(rows, row)
		}
		return w.Table(headers, rows)
	case FormatCSV:
		fmt.Fprintln(w.out, strings.Join(headers, ","))
		for _, item := range items {
			vals := make([]string, len(headers))
			for i, h := range headers {
				if v, ok := item[h]; ok {
					vals[i] = fmt.Sprintf("%v", v)
				}
			}
			fmt.Fprintln(w.out, strings.Join(vals, ","))
		}
	}
	return nil
}
