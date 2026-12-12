package i18n

// The keys Go code uses (i18n-sign-in design.md Decision 3): every key that reaches a page or a mail
// through a struct field or a function rather than a template literal. The catalog check reads this
// file; a key is never computed.
const (
	// The built-in heading, and the client band's sentence for assistive technology.
	LoginHeading        Key = "login.heading"
	BandSigningIn       Key = "band.signing_in"
	BandCreatingAccount Key = "band.creating_account"

	// Built-in names a page shows where it would show an application's.
	AppMyProfile            Key = "app.my_profile"
	AppThis                 Key = "app.this"
	AppAdministration       Key = "app.administration"
	AppThisInline           Key = "app.this_inline"
	AppAdministrationInline Key = "app.administration_inline"

	// Errors and notices.
	MsgAdminFailed       Key = "msg.admin_failed"
	MsgAdminOpening      Key = "msg.admin_opening"
	MsgCodeWrong         Key = "msg.code_wrong"
	MsgCodeEmpty         Key = "msg.code_empty"
	MsgCodeDigit         Key = "msg.code_digit"
	MsgCodeResent        Key = "msg.code_resent"
	MsgEnrolCode         Key = "msg.enrol_code"
	MsgEnrolExpired      Key = "msg.enrol_expired"
	MsgEnrolNewQR        Key = "msg.enrol_new_qr"
	MsgPasskeyNotAdd     Key = "msg.passkey_not_added"
	MsgTooManyPasskeys   Key = "msg.too_many_passkeys"
	MsgPasskeyName       Key = "msg.passkey_name"
	MsgBadAuthorize      Key = "msg.bad_authorize"
	MsgReturnTooLong     Key = "msg.return_too_long"
	MsgBadLogout         Key = "msg.bad_logout"
	MsgSignOutAll        Key = "msg.sign_out_all"
	MsgSignedOut         Key = "msg.signed_out"
	MsgSignupClosed      Key = "msg.signup_closed"
	MsgSignupNoLonger    Key = "msg.signup_no_longer"
	MsgSignupExists      Key = "msg.signup_exists"
	MsgUsernameTaken     Key = "msg.username_taken"
	MsgEmailTaken        Key = "msg.email_taken"
	MsgAwaiting          Key = "msg.awaiting"
	MsgCreatedAwaiting   Key = "msg.created_awaiting"
	MsgCheckEmail        Key = "msg.check_email"
	MsgBadCredentials    Key = "msg.bad_credentials"
	MsgInvalidLink       Key = "msg.invalid_link"
	MsgFormExpired       Key = "msg.form_expired"
	MsgMismatch          Key = "msg.mismatch"
	MsgWrongFactor       Key = "msg.wrong_factor"
	MsgPasskeyFailed     Key = "msg.passkey_failed"
	MsgPasskeyHint       Key = "msg.passkey_hint"
	MsgPasskeyFailedHint Key = "msg.passkey_failed_hint"
	MsgPasswordMin       Key = "msg.password_min"
	MsgPasswordMax       Key = "msg.password_max"
	MsgPasswordName      Key = "msg.password_name"
	MsgThrottled         Key = "msg.throttled"
	MsgError             Key = "msg.error"
	MsgErrorRef          Key = "msg.error_ref"
	MsgRequiresTwoStep   Key = "msg.requires_two_step"
	MsgRequiresPasskey   Key = "msg.requires_passkey"
	MsgNoAccess          Key = "msg.no_access"

	// The device flow's notices (device-code design.md Decision 13).
	MsgDeviceCodeWrong     Key = "msg.device_code_wrong"
	MsgDeviceCodeMalformed Key = "msg.device_code_malformed"
	MsgDeviceExpired       Key = "msg.device_expired"
	MsgDeviceUnmeetable    Key = "msg.device_unmeetable"
	MsgDeviceDone          Key = "msg.device_done"
	MsgDeviceCancelled     Key = "msg.device_cancelled"

	// Link texts of notices.
	LinkSignIn       Key = "common.sign_in"
	LinkSignOut      Key = "common.sign_out"
	LinkContinue     Key = "common.continue"
	LinkTryAgain     Key = "common.try_again"
	LinkSignUpAgain  Key = "signup.again"
	LinkSetUpTwoStep Key = "common.setup_two_step"
	LinkAddPasskey   Key = "common.add_passkey"

	// The consent page's rows: the word shown, and what assistive technology reads.
	ScopeProfile      Key = "scope.profile"
	ScopeProfileLabel Key = "scope.profile_label"
	ScopeEmail        Key = "scope.email"
	ScopeGroups       Key = "scope.groups"
	ScopeOffline      Key = "scope.offline"
	ScopeOfflineLabel Key = "scope.offline_label"

	// Refusals of a sign-up field (web/signup.go maps directory's reasons to these).
	FieldRequired   Key = "field.required"
	FieldTooLong    Key = "field.too_long"
	FieldEmailBare  Key = "field.email_bare"
	FieldWhiteSpace Key = "field.white_space"
	FieldControl    Key = "field.control"
	FieldTrim       Key = "field.trim"
	FieldAt         Key = "field.at"
	FieldInvalid    Key = "field.invalid"

	// Dates in mails.
	DateLong    Key = "date.long"
	DateMonth1  Key = "date.month.1"
	DateMonth2  Key = "date.month.2"
	DateMonth3  Key = "date.month.3"
	DateMonth4  Key = "date.month.4"
	DateMonth5  Key = "date.month.5"
	DateMonth6  Key = "date.month.6"
	DateMonth7  Key = "date.month.7"
	DateMonth8  Key = "date.month.8"
	DateMonth9  Key = "date.month.9"
	DateMonth10 Key = "date.month.10"
	DateMonth11 Key = "date.month.11"
	DateMonth12 Key = "date.month.12"
)
