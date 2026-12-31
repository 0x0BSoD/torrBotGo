package transmission

import (
	"errors"
	"net/http"
	"sync/atomic"
	"time"
)

const (
	rpcTimeout    = 30 * time.Second
	sessionHeader = "X-Transmission-Session-Id"
)

var errSessionRejected = errors.New("transmission keeps answering 409, session id rejected")

// sessionTransport does the Transmission CSRF handshake itself. The RPC library
// retries a 409 by unbounded recursion with open bodies, so it must never see one.
type sessionTransport struct {
	id atomic.Value // string
}

func (s *sessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for range 2 {
		r := req.Clone(req.Context())
		if req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			r.Body = body
		}
		if id, ok := s.id.Load().(string); ok {
			r.Header.Set(sessionHeader, id)
		}

		resp, err := http.DefaultTransport.RoundTrip(r)
		if err != nil || resp.StatusCode != http.StatusConflict {
			return resp, err
		}
		_ = resp.Body.Close()
		s.id.Store(resp.Header.Get(sessionHeader))
	}
	return nil, errSessionRejected
}
