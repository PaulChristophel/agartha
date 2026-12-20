package jid

import "github.com/PaulChristophel/agartha/server/config"

var (
	table        string
	returnsTable string
	useJSONB     bool
)

func SetOptions(saltTables config.SaltDBTables) {
	table = saltTables.JIDs
	returnsTable = saltTables.SaltReturns
	useJSONB = saltTables.UseJSONB
}
