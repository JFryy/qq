package util

import (
	"bytes"
	"encoding/csv"
)

// WriteRow writes one delimited record to w. encoding/csv writes a record
// whose only field is empty as a blank line, and both its reader and most
// other readers skip blank lines, so that record would disappear on the way
// back in (#67). Write that one case as `""` instead; every other record goes
// through w unchanged, so newlines inside quoted fields are left alone.
func WriteRow(w *csv.Writer, buf *bytes.Buffer, row []string) error {
	if len(row) == 1 && row[0] == "" {
		w.Flush()
		if err := w.Error(); err != nil {
			return err
		}
		if w.UseCRLF {
			_, err := buf.WriteString("\"\"\r\n")
			return err
		}
		_, err := buf.WriteString("\"\"\n")
		return err
	}
	return w.Write(row)
}
