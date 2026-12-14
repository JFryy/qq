package util

import "bytes"

// QuoteEmptySingleFieldLines rewrites every blank line of a delimited output
// into `""`. A record with a single empty field is written as a blank line,
// and both encoding/csv and most readers treat a blank line as no record at
// all, so the row would be dropped on the way back in (#67). `""` is the
// quoted form of that record and reads back as one empty field. A blank line
// can only be a record of its own: a newline inside a quoted field follows
// the opening quote, never column 0.
func QuoteEmptySingleFieldLines(out []byte, useCRLF bool) []byte {
	blank := []byte("\n")
	quoted := []byte("\"\"\n")
	if useCRLF {
		blank = []byte("\r\n")
		quoted = []byte("\"\"\r\n")
	}
	var buf bytes.Buffer
	for i, line := range bytes.SplitAfter(out, blank) {
		if i > 0 && len(line) == 0 {
			break
		}
		if bytes.Equal(line, blank) {
			buf.Write(quoted)
			continue
		}
		buf.Write(line)
	}
	return buf.Bytes()
}
