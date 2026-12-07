package hooks

import (
	"errors"
	"fmt"
	"io"
	"math"
)

const maxEventBytes = 1 << 20

func readEvent(mode string, in io.Reader) ([]byte, error) {
	if mode != "observe" && mode != "enforce" {
		return nil, errors.New("mode must be observe or enforce")
	}
	data, err := io.ReadAll(io.LimitReader(in, maxEventBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read hook event: %w", err)
	}
	if len(data) > maxEventBytes {
		return nil, errors.New("hook event too large")
	}
	return data, nil
}

func setLimit(req *GateRequest, limit int) error {
	if limit <= 0 {
		return nil
	}
	if req.StartLine == 0 {
		req.StartLine = 1
	}
	if limit-1 > math.MaxInt-req.StartLine {
		return errors.New("read range exceeds maximum integer")
	}
	req.EndLine = req.StartLine + (limit - 1)
	req.HasRange = true
	return nil
}
