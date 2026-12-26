// Package rpc has what the RPC handlers of the services do alike.
package rpc

import (
	"errors"
	"log"

	"connectrpc.com/connect"
)

// Internal hides what went wrong from the client, because it can have a part of
// a query in it. The log says it, after the name of the area. An error that is
// for the client already stays as it is.
func Internal(area string, err error) error {
	if connect.CodeOf(err) != connect.CodeUnknown {
		return err
	}
	log.Printf("%s: %v", area, err)
	return connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
}
