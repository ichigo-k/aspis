package rpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"aspis/internal/sshx"
)

// RemoteCommand is what the client executes over SSH to reach aspd.
var RemoteCommand = []string{"aspd", "rpc"}

// Call invokes method on the aspd behind host and decodes the result into out
// (out may be nil).
func Call(ctx context.Context, r sshx.Runner, host, method string, params, out any) error {
	req := Request{Method: method}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		req.Params = b
	}
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	var stdout, stderr bytes.Buffer
	if err := r.Run(ctx, host, RemoteCommand, bytes.NewReader(append(line, '\n')), &stdout, &stderr); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "aspd: command not found") || strings.Contains(msg, "aspd: not found") {
			return fmt.Errorf("aspd is not installed on %s", host)
		}
		if msg != "" {
			return fmt.Errorf("%s: %w: %s", host, err, msg)
		}
		return fmt.Errorf("%s: %w", host, err)
	}
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	if !sc.Scan() {
		return fmt.Errorf("%s: empty response from aspd", host)
	}
	var resp Response
	if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
		return fmt.Errorf("%s: bad response from aspd: %w", host, err)
	}
	if resp.Error != nil {
		return resp.Error
	}
	if out != nil && len(resp.Result) > 0 {
		return json.Unmarshal(resp.Result, out)
	}
	return nil
}
