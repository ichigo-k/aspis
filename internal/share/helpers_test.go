package share

import (
	"bytes"
	"os"
)

func readFile(p string) ([]byte, error) { return os.ReadFile(p) }
func contains(b []byte, s string) bool  { return bytes.Contains(b, []byte(s)) }
