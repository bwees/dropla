package models

import "github.com/skudra-go/ant"

type Tables struct {
	ant.Context
	Users          ant.Table[User]
	Sessions       ant.Table[Session]
	AccessTokens   ant.Table[AccessToken]
	Shares         ant.Table[Share]
	ShareFiles     ant.Table[ShareFile]
	PendingUploads ant.Table[PendingUpload]
}

// A query names a column with a pointer to a field of these variables.
var (
	Users          = ant.Fields[User]()
	Sessions       = ant.Fields[Session]()
	AccessTokens   = ant.Fields[AccessToken]()
	Shares         = ant.Fields[Share]()
	ShareFiles     = ant.Fields[ShareFile]()
	PendingUploads = ant.Fields[PendingUpload]()
)
