package enroll

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"aspis/internal/rpc"
)

// Post sends one enrollment request to addr (host:port) over TLS 1.3 and
// accepts the server only if its certificate matches pin (see Pin). The
// certificate is not checked any other way; the pin is the whole trust.
func Post(ctx context.Context, addr, pin, kind string, params, out any) error {
	pin = CleanPin(pin)
	if len(pin) != 16 {
		return errors.New("the invite code has no valid server fingerprint")
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(struct {
		Kind   string          `json:"kind"`
		Params json.RawMessage `json:"params"`
	}{kind, raw})

	tc := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // replaced by the pin check below
		VerifyPeerCertificate: func(certs [][]byte, _ [][]*x509.Certificate) error {
			if len(certs) == 0 || Pin(certs[0]) != pin {
				return errors.New("server fingerprint does not match the invite (wrong server, or someone is in the way)")
			}
			return nil
		},
	}
	hc := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tc,
			DialContext:     (&net.Dialer{Timeout: 8 * time.Second}).DialContext,
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+addr+"/v1/enroll", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *rpc.Error      `json:"error"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return fmt.Errorf("bad answer from server (HTTP %d)", resp.StatusCode)
	}
	if env.Error != nil {
		return env.Error
	}
	if out != nil {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}
