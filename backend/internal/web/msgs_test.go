package web

import "gitlab.rand0m.me/share/idp/backend/internal/i18n"

// The English texts of the messages the tests look for.
var (
	msgAdminFailed     = en(i18n.MsgAdminFailed)
	msgBadCredentials  = en(i18n.MsgBadCredentials)
	msgBadLogout       = en(i18n.MsgBadLogout)
	msgCodeDigit       = en(i18n.MsgCodeDigit)
	msgCodeEmpty       = en(i18n.MsgCodeEmpty)
	msgCodeResent      = en(i18n.MsgCodeResent)
	msgCreatedAwaiting = en(i18n.MsgCreatedAwaiting)
	msgEnrolCode       = en(i18n.MsgEnrolCode)
	msgEnrolNewQR      = en(i18n.MsgEnrolNewQR)
	msgFormExpired     = en(i18n.MsgFormExpired)
	msgInvalidLink     = en(i18n.MsgInvalidLink)
	msgMismatch        = en(i18n.MsgMismatch)
	msgPasskeyFailed   = en(i18n.MsgPasskeyFailed)
	msgPasskeyHint     = en(i18n.MsgPasskeyHint)
	msgSignupExists    = en(i18n.MsgSignupExists)
	msgUsernameTaken   = en(i18n.MsgUsernameTaken)
	msgWrongFactor     = en(i18n.MsgWrongFactor)
)

// en is a message's English text.
func en(m i18n.Message) string { return m.In("en") }
