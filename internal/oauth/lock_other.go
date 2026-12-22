//go:build !unix

package oauth

import "errors"

func (s *Store[T]) Lock(string) (func(), error) {
	return nil, errors.New("provider credential locking requires a Unix platform")
}
