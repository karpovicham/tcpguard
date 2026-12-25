package tcpguard

import "errors"

// Code is a wire error. Only return public, stable codes from handlers.
type Code string

func (c Code) Error() string { return string(c) }

const (
	TimedOut        Code = "REQUEST_TIMEOUT"
	Invalid         Code = "INVALID_REQUEST"
	Unknown         Code = "UNKNOWN_METHOD"
	Unauthenticated Code = "UNAUTHENTICATED"
	Limited         Code = "RATE_LIMITED"
	Internal        Code = "INTERNAL"
	TooLarge        Code = "FRAME_TOO_LARGE"
)

var ErrServerClosed = errors.New("tcpguard: server already shut down")
