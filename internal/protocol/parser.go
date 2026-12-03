package protocol

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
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
		if length < 0 {
			// Null bulk string ($-1)
			args = append(args, "")
			if _, err := reader.ReadString('\n'); err != nil {
				return "", nil, err
			}
			continue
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
