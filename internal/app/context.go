package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// maxContextBytes keeps the context from crowding out the conversation.
const maxContextBytes = 16 << 10

// readContext loads the operator's description of the network. An empty path
// means there is none.
func readContext(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("context file: %w", err)
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxContextBytes+1))
	if err != nil {
		return "", fmt.Errorf("context file: %w", err)
	}
	if len(content) > maxContextBytes {
		return "", fmt.Errorf("context file is larger than %d bytes", maxContextBytes)
	}
	if !utf8.Valid(content) {
		return "", errors.New("context file is not UTF-8 text")
	}
	return strings.TrimSpace(string(content)), nil
}
