package service

import "errors"

var (
	ErrCannotMessageSelf    = errors.New("cannot message yourself")
	ErrConversationNotFound = errors.New("conversation not found")
	ErrMessageNotFound      = errors.New("message not found")
	ErrForbidden            = errors.New("forbidden")
)
