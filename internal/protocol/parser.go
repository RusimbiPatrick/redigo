package protocol

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

const (
	// maxBulkLength is the largest bulk string we will accept (512 MB,
	// matching Redis' proto-max-bulk-len default).
	maxBulkLength = 512 * 1024 * 1024
	// maxArrayLength is the largest multibulk header we will accept.
	maxArrayLength = 1024 * 1024
)

// Parse reads a single RESP command from reader. It is safe to call
// repeatedly on the same reader, so commands split across TCP reads are
// reassembled correctly.
func Parse(reader *bufio.Reader) (string, []string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", nil, err
	}
	if len(line) == 0 {
		return "", nil, errors.New("empty command")
	}
	if line[0] == '*' {
		return parseArray(reader, line)
	}
	return parseInLine(line)
}

func parseInLine(line string) (string, []string, error) {
	line = strings.TrimSpace(line)
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return "", nil, errors.New("empty command")
	}
	return strings.ToUpper(parts[0]), parts[1:], nil
}

func parseArray(reader *bufio.Reader, header string) (string, []string, error) {
	count, err := strconv.Atoi(strings.TrimSpace(header[1:]))
	if err != nil {
		return "", nil, err
	}
	if count < 0 || count > maxArrayLength {
		return "", nil, errors.New("invalid multibulk length")
	}
	var args []string
	for i := 0; i < count; i++ {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", nil, err
		}
		line = strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '$' {
			return "", nil, errors.New("invalid array format")
		}
		length, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", nil, err
		}
		if length == -1 {
			// Null bulk string ($-1): no payload and no trailing CRLF.
			args = append(args, "")
			continue
		}
		if length < 0 || length > maxBulkLength {
			return "", nil, errors.New("invalid bulk length")
		}
		buf := make([]byte, length)
		if _, err := io.ReadFull(reader, buf); err != nil {
			return "", nil, err
		}
		args = append(args, string(buf))
		if _, err := reader.ReadString('\n'); err != nil {
			return "", nil, err
		}
	}
	if len(args) == 0 {
		return "", nil, errors.New("empty command")
	}
	return strings.ToUpper(args[0]), args[1:], nil
}
